package main

import (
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
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func unsetTestEnv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "") // Restore the original value during cleanup.
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

// Generate throwaway keys and check the actual HTTP requests without
// opening a network connection or using the developer's credentials.
func testKeyPEM(t *testing.T, kind string) []byte {
	t.Helper()
	var block pem.Block
	block.Type = "PRIVATE KEY"
	var err error
	switch kind {
	case "ed25519":
		_, key, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		block.Bytes, err = x509.MarshalPKCS8PrivateKey(key)
	case "rsa", "rsa-pkcs8":
		key, e := rsa.GenerateKey(rand.Reader, 2048)
		if e != nil {
			t.Fatal(e)
		}
		if kind == "rsa" {
			block.Type = "RSA PRIVATE KEY"
			block.Bytes = x509.MarshalPKCS1PrivateKey(key)
		} else {
			block.Bytes, err = x509.MarshalPKCS8PrivateKey(key)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&block)
}

func testCredentials(t *testing.T, kind string) *credentials {
	t.Helper()
	unsetTestEnv(t, "KALSHI_PRIVATE_KEY_PEM")
	path := filepath.Join(t.TempDir(), "test.key")
	if err := os.WriteFile(path, testKeyPEM(t, kind), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KALSHI_API_KEY_ID", "local-test-id")
	t.Setenv("KALSHI_PRIVATE_KEY_PATH", path)
	cred, err := loadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	return cred
}

const keyList = `{"api_keys":[{"api_key_id":"other","scopes":["read","write"]},{"api_key_id":"local-test-id","scopes":["read"]}]}`
const budgetFixture = `{"usage_tier":"basic","read":{"refill_rate":200,"bucket_capacity":600}}`

func TestSignedReads(t *testing.T) {
	for _, kind := range []string{"ed25519", "rsa", "rsa-pkcs8"} {
		t.Run(kind, func(t *testing.T) {
			r := captured(t)
			r.auth = testCredentials(t, kind)
			r.data["api_keys"] = keyList
			r.data["account/limits"] = budgetFixture
			next := r.transport
			r.transport = roundTrip(func(req *http.Request) (*http.Response, error) {
				ts := strconv.FormatInt(r.nowUTC.UnixMilli(), 10)
				if req.Header.Get("KALSHI-ACCESS-KEY") != "local-test-id" || req.Header.Get("KALSHI-ACCESS-TIMESTAMP") != ts || len(req.Header) != 3 {
					t.Fatal("wrong authentication headers")
				}
				sig, err := base64.StdEncoding.DecodeString(req.Header.Get("KALSHI-ACCESS-SIGNATURE"))
				if err != nil {
					t.Fatal(err)
				}
				// The events request includes a query which must be excluded.
				msg := []byte(ts + "GET" + req.URL.Path)
				switch key := r.auth.key.Public().(type) {
				case ed25519.PublicKey:
					if !ed25519.Verify(key, msg, sig) {
						t.Fatal("invalid Ed25519 signature")
					}
				case *rsa.PublicKey:
					h := sha256.Sum256(msg)
					err := rsa.VerifyPSS(key, crypto.SHA256, h[:], sig, &rsa.PSSOptions{SaltLength: 32})
					if err != nil {
						t.Fatal(err)
					}
				default:
					t.Fatal("unexpected key type")
				}
				r.nowUTC = r.nowUTC.Add(10 * time.Millisecond)
				return next.RoundTrip(req)
			})
			limits, err := r.checkAuth(t.Context())
			if err != nil || limits.Tier != "basic" || limits.Read.Rate != 200 || limits.Read.Capacity != 600 {
				t.Fatal(limits, err)
			}
			ticket := r.draft(t.Context(), order())
			contains(t, ticket, "READY", notice, "premium before fees $1.92")
			if strings.Contains(ticket, r.auth.id) || strings.Contains(ticket, "basic") {
				t.Fatal("private metadata in ticket")
			}
			if strings.Join(r.calls, ",") != "api_keys,account/limits,markets/"+joss+","+eventPath+","+seriesPath {
				t.Fatal(r.calls)
			}
		})
	}
}

func TestBadKeyConfiguration(t *testing.T) {
	unsetTestEnv(t, "KALSHI_PRIVATE_KEY_PEM")
	t.Setenv("KALSHI_API_KEY_ID", "")
	t.Setenv("KALSHI_PRIVATE_KEY_PATH", "")
	if _, err := loadCredentials(); !errors.Is(err, errConfig) {
		t.Fatal(err)
	}
	t.Setenv("KALSHI_API_KEY_ID", "test")
	if _, err := loadCredentials(); !errors.Is(err, errConfig) {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "private")
	t.Setenv("KALSHI_PRIVATE_KEY_PATH", path)
	if err := os.WriteFile(path, []byte("test-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCredentials(); !errors.Is(err, errKey) {
		t.Fatal("malformed key accepted or echoed")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := loadCredentials(); err == nil || !strings.Contains(err.Error(), "chmod") {
			t.Fatal("unsafe file mode")
		}
	}
}

func TestCredentialSources(t *testing.T) {
	for _, name := range []string{"KALSHI_API_KEY_ID", "KALSHI_PRIVATE_KEY_PATH", "KALSHI_PRIVATE_KEY_PEM"} {
		unsetTestEnv(t, name)
	}
	if c, err := loadCredentials(); c != nil || err != nil {
		t.Fatal("expected public mode")
	}
	secret := string(testKeyPEM(t, "ed25519"))
	t.Setenv("KALSHI_PRIVATE_KEY_PEM", secret)
	if _, err := loadCredentials(); !errors.Is(err, errConfig) {
		t.Fatal("accepted a secret without an ID")
	}
	t.Setenv("KALSHI_API_KEY_ID", "local-test-id")
	c, err := loadCredentials()
	if err != nil || c == nil || c.id != "local-test-id" {
		t.Fatal("multiline secret failed")
	}
	for _, invalid := range []string{"", "test-secret", secret + secret, secret + strings.Repeat(" ", maxKeySize)} {
		t.Setenv("KALSHI_PRIVATE_KEY_PEM", invalid)
		if _, err := loadCredentials(); !errors.Is(err, errKey) {
			t.Fatal("malformed secret accepted or echoed")
		}
	}
	testCredentials(t, "ed25519")
	t.Setenv("KALSHI_PRIVATE_KEY_PEM", secret)
	if _, err := loadCredentials(); !errors.Is(err, errConfig) {
		t.Fatal("accepted two key sources")
	}
}

func TestScopeCheck(t *testing.T) {
	r := captured(t)
	if _, err := r.checkAuth(t.Context()); !errors.Is(err, errConfig) {
		t.Fatal(err)
	}
	r.auth = testCredentials(t, "ed25519")
	for _, scopes := range []string{`["read","write"]`, `["read","write::trade"]`, `["read","write::transfer"]`, `[]`, `null`} {
		r.data["api_keys"] = strings.Replace(keyList, `["read"]`, scopes, 1)
		if _, err := r.checkAuth(t.Context()); !errors.Is(err, errScope) {
			t.Fatal(scopes, err)
		}
	}
	r.data["api_keys"] = `{"api_keys":[]}`
	if _, err := r.checkAuth(t.Context()); !errors.Is(err, errScope) {
		t.Fatal(err)
	}
	r.data["api_keys"] = keyList
	r.data["account/limits"] = "{}"
	if _, err := r.checkAuth(t.Context()); err == nil {
		t.Fatal("missing read limits")
	}
}

func TestNoUnsignedFallbackOrRedirect(t *testing.T) {
	r := captured(t)
	r.auth = testCredentials(t, "ed25519")
	for _, status := range []int{401, 403, 302} {
		calls := 0
		r.transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			if req.Header.Get("KALSHI-ACCESS-SIGNATURE") == "" {
				t.Fatal("unsigned retry")
			}
			return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://example.org/"}}, Body: io.NopCloser(strings.NewReader("sensitive error details"))}, nil
		})
		_, err := r.checkAuth(t.Context())
		if err == nil || strings.Contains(err.Error(), "sensitive") || calls != 1 {
			t.Fatal(err, calls)
		}
		if status != 302 {
			contains(t, r.draft(t.Context(), order()), "BLOCKED", "authentication failed")
			if calls != 2 {
				t.Fatal(calls)
			}
		}
	}
}

func TestPacingAndBackoff(t *testing.T) {
	if readRate(200) != 5 || readRate(40) != 2 {
		t.Fatal("incorrect read pacing")
	}
	r := captured(t)
	r.throttle = newThrottle()
	calls := 0
	r.transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 429, Body: http.NoBody}, nil
	})
	contains(t, r.draft(t.Context(), order()), "BLOCKED", "rate limit")
	if calls != 1 || r.throttle.delay != time.Second {
		t.Fatal(calls)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	if err := r.throttle.wait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	contains(t, r.draft(t.Context(), order()), "BLOCKED", "rate limit")
	if calls != 1 {
		t.Fatal("sent request while backing off")
	}
	r.throttle.until = time.Now().Add(-time.Second)
	r.throttle.backoff()
	if r.throttle.delay != 2*time.Second {
		t.Fatal("expected exponential backoff")
	}
}

func TestLimitDuringFeeRead(t *testing.T) {
	r := captured(t)
	next := r.transport
	r.transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/series/KXPRESPERSON") {
			return &http.Response{StatusCode: 429, Body: http.NoBody}, nil
		}
		return next.RoundTrip(req)
	})
	contains(t, r.draft(t.Context(), order()), "BLOCKED", "rate limit", "premium before fees $1.92", "Fee unknown")
}
