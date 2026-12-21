// Package kalshi reads market and fee metadata from a fixed set of exchange endpoints.
package kalshi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

const api = "https://external-api.kalshi.com/trade-api/v2/"
const maxResponse = 64 << 10

var identifier = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{0,127}$`)

// Client shares its HTTP transport and request budget across concurrent calls.
type Client struct {
	auth     *credentials
	throttle *throttle
	http     *http.Client
	now      func() time.Time
}

// New verifies optional credentials before returning a client. When requireAuth
// is true, missing credentials are an error even for a public endpoint.
func New(ctx context.Context, configPath string, requireAuth bool) (*Client, Limits, error) {
	auth, err := credentialsFor(configPath)
	if err != nil {
		return nil, Limits{}, err
	}
	client := &Client{
		auth: auth, now: time.Now, throttle: newThrottle(),
		http: newHTTPClient(nil),
	}
	if auth == nil && !requireAuth {
		return client, Limits{}, nil
	}
	limits, err := client.checkAuth(ctx)
	if err != nil {
		return nil, Limits{}, err
	}
	client.throttle.pace.SetLimit(readRate(limits.Read.Rate))
	return client, limits, nil
}

// Signed reports whether New verified credentials for this client.
func (x *Client) Signed() bool { return x.auth != nil }

func newHTTPClient(transport http.RoundTripper) *http.Client {
	return &http.Client{
		Transport:     transport,
		Timeout:       6 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

var ErrStale = errors.New("stale or undated exchange response")

// Only identifiers vary. Don't follow redirects or accept URLs from callers,
// including links in exchange data.
func (x *Client) path(resource, id string) (string, error) {
	switch resource {
	case "markets", "events", "series":
		if !ValidTicker(id) {
			return "", errors.New("invalid identifier")
		}
		path := resource + "/" + id
		if resource == "events" {
			path += "?exclude_markets=true"
		}
		return path, nil
	case "api_keys", "account/limits":
		if id != "" || x.auth == nil {
			return "", errConfig
		}
		return resource, nil
	default:
		return "", errors.New("unsupported resource")
	}
}

func (x *Client) get(ctx context.Context, resource, id string, out any) error {
	path, err := x.path(resource, id)
	if err != nil {
		return err
	}
	return x.getPath(ctx, path, maxResponse, out)
}

// getPath is private to the fixed-origin endpoint adapters. Each supplies a
// validated path and a size ceiling appropriate to the response shape.
func (x *Client) getPath(ctx context.Context, path string, maxBytes int64, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api+path, nil)
	if err != nil {
		return err
	}
	if x.throttle != nil {
		if err := x.throttle.wait(ctx); err != nil {
			return err
		}
	}
	if x.auth != nil {
		if err := x.auth.sign(req, x.now()); err != nil {
			return err
		}
	}
	resp, err := x.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusTooManyRequests:
		if x.throttle != nil {
			x.throttle.backoff()
		}
		return ErrLimited
	case http.StatusUnauthorized, http.StatusForbidden:
		if x.auth != nil {
			return ErrAuth
		}
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return err
	}
	if int64(len(body)) > maxBytes {
		return errors.New("response too large")
	}

	if !fresh(resp.Header, x.now()) {
		return ErrStale
	}
	return json.Unmarshal(body, out)
}

// This checks snapshot age only. Neither Date nor updated_time dates a quote.
func fresh(headers http.Header, now time.Time) bool {
	date, err := http.ParseTime(headers.Get("Date"))
	if lag := now.Sub(date); err != nil || lag > 30*time.Second || lag < -30*time.Second {
		return false
	}
	if age := headers.Get("Age"); age != "" {
		seconds, err := strconv.ParseUint(age, 10, 64)
		if err != nil || seconds > 30 {
			return false
		}
	}
	return true
}
