package kalshi

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestExplicitProfile(t *testing.T) {
	creds := testCredentials(t, "ed25519")
	ref := Profile{KeyID: creds.id, KeyPath: os.Getenv("KALSHI_PRIVATE_KEY_PATH")}
	data, err := json.Marshal(ref)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "account.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KALSHI_API_KEY_ID", "other-identity")
	t.Setenv("KALSHI_PRIVATE_KEY_PATH", "")
	got, err := credentialsFor(path)
	if err != nil || got.id != ref.KeyID {
		t.Fatal("profile did not take precedence", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := credentialsFor(path); !errors.Is(err, errProfile) {
			t.Fatal("unsafe file mode accepted")
		}
	}
}

func TestBrokenProfileNeverFallsBack(t *testing.T) {
	testCredentials(t, "ed25519")
	path := filepath.Join(t.TempDir(), "account.json")
	if _, err := credentialsFor(path); !errors.Is(err, errProfile) {
		t.Fatal(err)
	}
	for _, bad := range []string{"", `{}`, `{"key_id":"test","private_key_path":"relative"}`,
		`{"key_id":"test","private_key_path":"/missing","pem":"secret"}`, `{}{}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := credentialsFor(path); !errors.Is(err, errProfile) {
			t.Fatal("invalid profile accepted or leaked")
		}
	}
}

func TestPublicModeIsExplicit(t *testing.T) {
	testCredentials(t, "ed25519")
	path := filepath.Join(t.TempDir(), "account.json")
	for _, data := range []string{`{"public":false}`, `{"public":true,"key_id":"test"}`, `{"public":true,"private_key_path":"test"}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := credentialsFor(path); !errors.Is(err, errProfile) {
			t.Fatal("ambiguous or incomplete mode accepted")
		}
	}
	if err := os.WriteFile(path, []byte(`{"public":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if c, err := credentialsFor(path); c != nil || err != nil {
		t.Fatal("inherited credentials in public profile")
	}
	if _, _, err := New(t.Context(), path, true); !errors.Is(err, errConfig) {
		t.Fatal("public profile passed authentication check")
	}
}
