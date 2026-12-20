package kalshi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// Profile selects public access or points to one private key on the execution host.
type Profile struct {
	Public  bool   `json:"public,omitempty"`
	KeyID   string `json:"key_id,omitempty"`
	KeyPath string `json:"private_key_path,omitempty"`
}

var errProfile = errors.New("cannot read the Kalcp profile. Rerun setup or check its permissions")

// An explicit profile never falls back to another account or unsigned mode.
func credentialsFor(path string) (*credentials, error) {
	if path == "" {
		return loadCredentials()
	}
	profile, err := ReadProfile(path)
	if err != nil {
		return nil, err
	}
	if profile.Public {
		return nil, nil
	}
	return readKey(profile.KeyID, profile.KeyPath)
}

// ReadProfile loads the saved reference without opening the private key.
func ReadProfile(path string) (Profile, error) {
	if !filepath.IsAbs(path) {
		return Profile{}, errProfile
	}
	f, err := os.Open(path)
	if err != nil {
		return Profile{}, errProfile
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<10 ||
		(runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return Profile{}, errProfile
	}
	data, err := io.ReadAll(io.LimitReader(f, (16<<10)+1))
	if err != nil || len(data) > 16<<10 {
		return Profile{}, errProfile
	}
	var profile Profile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&profile) != nil || dec.Decode(new(any)) != io.EOF {
		return Profile{}, errProfile
	}
	if profile.Public {
		if profile.KeyID != "" || profile.KeyPath != "" {
			return Profile{}, errProfile
		}
		return profile, nil
	}
	if !validToken.MatchString(profile.KeyID) || !filepath.IsAbs(profile.KeyPath) {
		return Profile{}, errProfile
	}
	return profile, nil
}
