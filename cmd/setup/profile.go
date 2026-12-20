package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/prabogey/kalcp/internal/kalshi"
)

// Build and verify in a staging directory on the same filesystem. Failed
// authentication must leave the previous executable and profile untouched.
type installation struct {
	binary, target, account string
	reuse, replace          bool
	profile                 kalshi.Profile
}

func (i installation) commit(check func(string, string, bool) error, register func() error) error {
	binary, target, account := i.binary, i.target, i.account
	reuse, replace := i.reuse, i.replace
	_, err := os.Lstat(account)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if reuse && err != nil {
		return errors.New("no saved profile found. Start a new install")
	}
	if !reuse && !replace && err == nil {
		return errors.New("profile already exists. Use --reuse to keep it or --replace to rotate credentials")
	}
	if errors.Is(err, os.ErrNotExist) {
		if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
			return errors.New("an installation target already exists without a profile. Review it before installing")
		}
	}
	profile := account
	if !reuse {
		data, err := json.Marshal(i.profile)
		if err != nil {
			return err
		}
		profile = filepath.Join(filepath.Dir(binary), "account.json")
		defer clear(data)
		if err := writePrivate(profile, data); err != nil {
			return err
		}
	}
	// Never replace the user's key, even through an alias or a reused profile.
	ref, err := kalshi.ReadProfile(profile)
	if err != nil {
		return err
	}
	if !ref.Public {
		if err := protectKey(ref.KeyPath, target, account); err != nil {
			return err
		}
	}
	// A client may still be running the installed executable (especially on
	// Windows). Keep identical binaries in place during account changes.
	keepBinary := sameBinary(binary, target)
	candidate := binary
	if keepBinary {
		candidate = target
	}
	if err := check(candidate, profile, ref.Public); err != nil {
		return err
	}
	// Keep the old files in the private staging directory until the client
	// confirms registration. Hard links preserve modes, ACLs and contents.
	var files [][2]string
	// On a first install write the verified profile first. If setup is killed
	// between renames, --reuse can recover a missing executable. A binary
	// without a profile is ambiguous and must never be overwritten.
	if !keepBinary && (reuse || replace) {
		files = append(files, [2]string{binary, target})
	}
	if !reuse {
		files = append(files, [2]string{profile, account})
	}
	if !keepBinary && !reuse && !replace {
		files = append(files, [2]string{binary, target})
	}
	type change struct {
		path    string
		existed bool
	}
	var committed []change
	stage := filepath.Dir(binary)
	backup := func(path string) string { return filepath.Join(stage, "old-"+filepath.Base(path)) }
	rollback := func(reason error) error {
		for i := len(committed) - 1; i >= 0; i-- {
			change := committed[i]
			var err error
			if change.existed {
				err = os.Rename(backup(change.path), change.path)
			} else {
				err = os.Remove(change.path)
			}
			if err != nil {
				reason = errRollback
			}
		}
		return reason
	}
	for _, file := range files {
		info, err := os.Lstat(file[1])
		if err == nil {
			if !info.Mode().IsRegular() || os.Link(file[1], backup(file[1])) != nil {
				return rollback(errStorage)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return rollback(errStorage)
		}
		if err := os.Rename(file[0], file[1]); err != nil {
			return rollback(errStorage)
		}
		committed = append(committed, change{file[1], info != nil})
	}
	if register != nil {
		if err := register(); err != nil {
			return rollback(err)
		}
	}
	return nil
}

func protectKey(path, target, account string) error {
	key, err := os.Stat(path)
	if err != nil || !key.Mode().IsRegular() {
		return errors.New("cannot locate a regular private key file")
	}
	for _, dest := range []string{target, account} {
		info, err := os.Stat(dest)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err == nil && os.SameFile(key, info) {
			return errors.New("move the private key away from the installation files before continuing")
		}
	}
	return nil
}

func digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func sameBinary(a, b string) bool {
	info, err := os.Lstat(b)
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0100 == 0) {
		return false
	}
	first, err := digest(a)
	if err != nil {
		return false
	}
	second, err := digest(b)
	return err == nil && first == second
}
