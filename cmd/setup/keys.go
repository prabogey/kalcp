package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/prabogey/kalcp/internal/kalshi"
)

// Only the compiled installer receives this one-shot binding. It is distinct
// from any credentials for a manually configured server.
const secretName = "KALCP_SETUP_KEY_ID"

var (
	errPrivate = errors.New("I couldn't secure Kalcp's storage. Retry on a private, writable host")
	errPending = errors.New("I couldn't use the pending key. Check the original host, or cancel this attempt and start over with a new public key")
	errExpired = errors.New("That connection request is out of date. Resume the latest request on this host")
	errSecret  = errors.New("I need the API Key ID in the private secret field. Retry there or keep the current setup. Never send it in chat")
)

// The installed command and profile must stay at their registered paths.
// Windows generated keys and pending state must never use the roaming root.
type setupPaths struct{ install, keys string }

func hostPaths(platform, config, local string) setupPaths {
	install := filepath.Join(config, "kalcp")
	if platform != "windows" {
		return setupPaths{install, install}
	}
	if !filepath.IsAbs(local) || within(config, local) {
		return setupPaths{install: install}
	}
	return setupPaths{install, filepath.Join(local, "kalcp")}
}

func within(parent, path string) bool {
	rel, err := filepath.Rel(parent, path)
	return err == nil && filepath.IsLocal(rel)
}

func (p setupPaths) secureKeys(create bool) error {
	// Unix uses the installation directory, already secured under the setup lock.
	if p.keys == p.install {
		return nil
	}
	if p.keys == "" {
		return errPrivate
	}
	if create && os.MkdirAll(p.keys, 0700) != nil {
		return errPrivate
	}
	info, err := os.Lstat(p.keys)
	if !create && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.IsDir() || !outsideCheckout(p.keys) {
		return errPrivate
	}
	roaming, err := filepath.EvalSymlinks(filepath.Dir(p.install))
	if err != nil {
		return errPrivate
	}
	resolved, err := filepath.EvalSymlinks(p.keys)
	if err != nil || within(roaming, resolved) {
		return errPrivate
	}
	return secureDirectory(p.keys)
}

// Older installations did not reserve the name "pending". Only the exact,
// private, versioned record written by setup is safe to remove automatically.
const markerPrefix = "kalcp-pending-v1:"

func readMarker(marker string, info os.FileInfo, prefix string) (string, error) {
	if !info.Mode().IsRegular() || info.Size() != int64(len(prefix)+32) {
		return "", errPending
	}
	if !privateFile(marker, info) {
		return "", errPrivate
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		return "", errPrivate
	}
	id, ok := strings.CutPrefix(string(data), prefix)
	if !ok || len(id) != 32 {
		return "", errPending
	}
	if _, err := hex.DecodeString(id); err != nil {
		return "", errPending
	}
	return id, nil
}

// The last desktop key can be pending, active, or neither (cancelled
// or superseded). Derive that state from the live pointers, even if the
// helper died between the profile rename and returning its result. This
// record is never used to authorize a finish or to locate a key.
const desktopPrefix = "kalcp-desktop-v1:"

func desktopKeyState(dir, active, pending string) string {
	file := filepath.Join(dir, "last-desktop")
	info, err := os.Lstat(file)
	if err != nil {
		return ""
	}
	id, err := readMarker(file, info, desktopPrefix)
	if err != nil {
		return ""
	}
	switch {
	case active != "" && id == fingerprint(active):
		return "active"
	case pending != "" && id == fingerprint(pending):
		return "pending"
	default:
		return "inactive"
	}
}

func rememberDesktopKey(dir, path string) error {
	file := filepath.Join(dir, "last-desktop")
	if info, err := os.Lstat(file); err == nil {
		if _, err := readMarker(file, info, desktopPrefix); err != nil {
			return errors.New("Kalcp couldn't safely replace its setup status record. Leave it in place and check the original computer and user")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return errPrivate
	}
	// Store only a digest of the randomly named local key path. No ID,
	// public key, private key, history or account data is needed.
	tmp := filepath.Join(dir, ".desktop-"+rand.Text())
	if err := writePrivate(tmp, []byte(desktopPrefix+fingerprint(path))); err != nil {
		return errPrivate
	}
	if err := os.Rename(tmp, file); err != nil {
		_ = os.Remove(tmp)
		return errStorage
	}
	return nil
}

func cancelPending(dir string, current kalshi.Profile, startOver bool) error {
	marker := filepath.Join(dir, "pending")
	info, err := os.Lstat(marker)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errPrivate
	}
	_, err = readMarker(marker, info, markerPrefix)
	if err == errPending && !startOver {
		// The file is not a usable authorization. Public mode and normal
		// cancellation must leave unrelated files in their original place.
		return nil
	}
	if err != nil && (err != errPending || !info.Mode().IsRegular()) {
		return err
	}
	if current.KeyPath != "" {
		key, statErr := os.Stat(current.KeyPath)
		if (statErr == nil && os.SameFile(info, key)) || (statErr != nil && !errors.Is(statErr, os.ErrNotExist)) {
			return errPrivate
		}
	}
	if err == errPending {
		// Explicit recovery only. Quarantine a damaged or ambiguous file
		// without guessing its contents or replacing an earlier backup.
		backup, e := os.MkdirTemp(dir, ".preserved-")
		if e != nil {
			return errPrivate
		}
		if os.Rename(marker, filepath.Join(backup, "pending")) != nil {
			return errPrivate
		}
		return nil
	}
	if os.Remove(marker) != nil {
		return errPrivate
	}
	return nil
}

// A delayed callback cannot authorize a subsequent, unrelated attempt.
func fingerprint(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:16])
}

// Each attempt gets its own permanent key. Only the pointer is temporary.
// Losing a connection between turns must never regenerate a registered key.
func pendingKey(dir string, create bool, current kalshi.Profile) (string, error) {
	marker := filepath.Join(dir, "pending")
	info, err := os.Lstat(marker)
	if err == nil {
		id, err := readMarker(marker, info, markerPrefix)
		if err != nil {
			return "", err
		}
		path := keyPath(dir, id)
		if current.KeyPath != path {
			return path, nil
		}
		// A previous finish committed the profile but was interrupted
		// before clearing its pointer. Never rotate onto the active key.
		if !create || os.Remove(marker) != nil {
			return "", errPending
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", errPrivate
	}
	if !create {
		return "", errPending
	}
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", errPrivate
	}
	defer clear(private)
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return "", errPrivate
	}
	defer clear(der)
	data := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	defer clear(data)
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", errPrivate
	}
	id := hex.EncodeToString(nonce[:])
	path := keyPath(dir, id)
	if err := writePrivate(path, data); err != nil {
		return "", errPrivate
	}
	if err := writePrivate(marker, []byte(markerPrefix+id)); err != nil {
		_ = os.Remove(path)
		return "", errPrivate
	}
	return path, nil
}

func keyPath(dir, id string) string {
	return filepath.Join(dir, "key-"+id+".pem")
}

func writePrivate(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil || !privateFile(path, info) {
		_ = f.Close()
		_ = os.Remove(path)
		return errPrivate
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// Derive the shareable PEM from the stored key on every retry. Never echo
// file contents, parse errors, or filenames from the private directory.
func publicKey(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1024 || !privateFile(path, info) {
		return "", errPending
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errPending
	}
	defer clear(data)
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return "", errPending
	}
	defer clear(block.Bytes)
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	private, ok := key.(ed25519.PrivateKey)
	if err != nil || !ok {
		return "", errPending
	}
	defer clear(private)
	pub, err := x509.MarshalPKIXPublicKey(private.Public())
	if err != nil {
		return "", errPending
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})), nil
}

func signedProfile(path, id, attempt string) (kalshi.Profile, error) {
	id = strings.TrimSpace(id)
	if !kalshi.ValidKeyID(id) {
		return kalshi.Profile{}, errSecret
	}
	if err := checkAttempt(path, attempt); err != nil {
		return kalshi.Profile{}, err
	}
	return kalshi.Profile{KeyID: id, KeyPath: path}, nil
}

func checkAttempt(path, attempt string) error {
	pub, err := publicKey(path)
	if err != nil {
		return err
	}
	if attempt != fingerprint(pub) {
		return errExpired
	}
	return nil
}
