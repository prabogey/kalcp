package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/prabogey/kalcp/internal/kalshi"
	"golang.org/x/term"
)

func prompt() (kalshi.Profile, error) {
	var ref kalshi.Profile
	fmt.Fprintln(os.Stderr, `Open https://kalshi.com/account/profile and find API Keys.
Use a production key with ONLY the read scope. Keep its private key file outside this checkout.
On macOS/Linux restrict the file to its owner (chmod 600). Never paste a PEM or a password.
Enter the key ID and existing file path in your own terminal. Both inputs are hidden.`)
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return ref, errors.New("a private terminal is required. Run go run ./cmd/setup locally, then let your agent use --reuse")
	}
	ask := func(label string) (string, error) {
		fmt.Fprint(os.Stderr, label)
		input, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		defer clear(input)
		if err != nil || len(input) == 0 || len(input) > 4096 || strings.Contains(string(input), "PRIVATE KEY") {
			return "", errors.New("missing or invalid input. Enter the ID and file path only")
		}
		return strings.TrimSpace(string(input)), nil
	}
	id, err := ask("Key ID: ")
	if err != nil {
		return ref, err
	}
	path, err := ask("Private key file path: ")
	if err != nil {
		return ref, err
	}
	path = strings.Trim(path, "\"'")
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return ref, err
		}
		path = filepath.Join(home, path[2:])
	}
	if !filepath.IsAbs(path) {
		return ref, errors.New("use an absolute file path or ~/path")
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return ref, errors.New("cannot locate the private key file")
	}
	root, err := filepath.EvalSymlinks(".")
	if err != nil {
		return ref, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return ref, err
	}
	if rel, err := filepath.Rel(root, path); err == nil && filepath.IsLocal(rel) {
		return ref, errors.New("move the private key outside the checkout before continuing")
	}
	return kalshi.Profile{KeyID: id, KeyPath: path}, nil
}

// Build and verify in a staging directory on the same filesystem. Failed
// authentication must leave the previous executable and profile untouched.
func install(binary, target, account string, reuse, replace bool, ask func() (kalshi.Profile, error), check func(string, string, bool) error) error {
	_, err := os.Lstat(account)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if reuse && err != nil {
		return errors.New("no saved profile found. Run setup interactively first")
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
		ref, err := ask()
		if err != nil {
			return err
		}
		data, err := json.Marshal(ref)
		if err != nil {
			return err
		}
		profile = filepath.Join(filepath.Dir(binary), "account.json")
		if err := os.WriteFile(profile, data, 0600); err != nil {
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
	if err := check(binary, profile, ref.Public); err != nil {
		return err
	}
	if err := os.Rename(binary, target); err != nil {
		return fmt.Errorf("cannot install binary. Close running Kalcp clients and retry: %w", err)
	}
	if !reuse {
		return os.Rename(profile, account)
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
