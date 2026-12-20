package kalshi

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"time"
)

type credentials struct {
	id  string
	key crypto.Signer
}

const maxKeySize = 16 << 10

var (
	validToken = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	errConfig  = errors.New("set KALSHI_API_KEY_ID and exactly one of KALSHI_PRIVATE_KEY_PATH (absolute file path) or KALSHI_PRIVATE_KEY_PEM (multiline secret)")
	errKey     = errors.New("expected one unencrypted Ed25519 or 2048-bit RSA private key in PEM format")
	errScope   = errors.New("could not verify read-only access. Use a dedicated production API key with only the read scope")
	ErrAuth    = errors.New("Kalshi authentication failed. Check the production key, read permission and system clock")
)

// The only credential source is the local process. Never take secrets or
// filenames from MCP arguments or echo parser errors that may include key data.
func loadCredentials() (*credentials, error) {
	id, hasID := os.LookupEnv("KALSHI_API_KEY_ID")
	path, hasPath := os.LookupEnv("KALSHI_PRIVATE_KEY_PATH")
	secret, hasPEM := os.LookupEnv("KALSHI_PRIVATE_KEY_PEM")
	if !hasID && !hasPath && !hasPEM {
		return nil, nil
	}
	if !validToken.MatchString(id) || hasPath == hasPEM {
		return nil, errConfig
	}
	var data []byte
	var err error
	if hasPath {
		data, err = readKeyFile(path)
		if err != nil {
			return nil, err
		}
	} else {
		// Only for hosts that can inject a secret into this process alone.
		if len(secret) == 0 || len(secret) > maxKeySize {
			return nil, errKey
		}
		data = []byte(secret)
	}
	defer clear(data)
	block, rest := pem.Decode(data)
	if block == nil || len(bytes.TrimSpace(rest)) > 0 {
		return nil, errKey
	}
	defer clear(block.Bytes)
	var parsed any
	switch block.Type {
	case "PRIVATE KEY":
		parsed, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	case "RSA PRIVATE KEY":
		parsed, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	default:
		return nil, errKey
	}
	if err != nil {
		return nil, errKey
	}
	switch k := parsed.(type) {
	case ed25519.PrivateKey:
		return &credentials{id, k}, nil
	case *rsa.PrivateKey:
		if k.N.BitLen() == 2048 {
			return &credentials{id, k}, nil
		}
	}
	return nil, errKey
}

func readKeyFile(path string) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, errConfig
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open Kalshi private key file")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errKey
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("restrict the Kalshi private key file to its owner (chmod 600)")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxKeySize+1))
	if err != nil || len(data) > maxKeySize {
		clear(data)
		return nil, errKey
	}
	return data, nil
}

// Sign only the fixed-origin GET assembled in Client.get, after pacing.
// Kalshi excludes query parameters from the pre-sign text.
func (c *credentials) sign(req *http.Request, now time.Time) error {
	stamp := strconv.FormatInt(now.UnixMilli(), 10)
	message := []byte(stamp + req.Method + req.URL.EscapedPath())
	var opts crypto.SignerOpts = crypto.Hash(0)
	if _, ok := c.key.(*rsa.PrivateKey); ok {
		digest := sha256.Sum256(message)
		message = digest[:]
		opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}
	}
	sig, err := c.key.Sign(rand.Reader, message, opts)
	if err != nil {
		return ErrAuth
	}
	req.Header.Set("KALSHI-ACCESS-KEY", c.id)
	req.Header.Set("KALSHI-ACCESS-TIMESTAMP", stamp)
	req.Header.Set("KALSHI-ACCESS-SIGNATURE", base64.StdEncoding.EncodeToString(sig))
	return nil
}

// Limits contains only the read budget and tier needed for startup.
type Limits struct {
	Tier string `json:"usage_tier"`
	Read struct {
		Rate     int `json:"refill_rate"`
		Capacity int `json:"bucket_capacity"`
	} `json:"read"`
}

// Public market responses can succeed even with invalid credentials. Verify
// permissions and budget once per authenticated process before serving MCP.
func (x *Client) checkAuth(ctx context.Context) (Limits, error) {
	var limits Limits
	if x.auth == nil {
		return limits, errConfig
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	// Kalshi has no single-key metadata GET. Ignore key names and other metadata.
	var list struct {
		Keys []struct {
			ID     string   `json:"api_key_id"`
			Scopes []string `json:"scopes"`
		} `json:"api_keys"`
	}
	if err := x.get(ctx, "api_keys", "", &list); err != nil {
		return limits, fmt.Errorf("Kalshi key check failed: %w", err)
	}
	found := false
	for _, k := range list.Keys {
		if k.ID != x.auth.id {
			continue
		}
		if found || len(k.Scopes) != 1 || k.Scopes[0] != "read" {
			return limits, errScope
		}
		found = true
	}
	if !found {
		return limits, errScope
	}
	if err := x.get(ctx, "account/limits", "", &limits); err != nil {
		return limits, fmt.Errorf("Kalshi account check failed: %w", err)
	}
	if !validToken.MatchString(limits.Tier) || limits.Read.Rate <= 0 || limits.Read.Capacity <= 0 {
		return limits, errors.New("invalid Kalshi read budget")
	}
	return limits, nil
}
