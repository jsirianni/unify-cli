// Package unifi implements the local UniFi Network UI API.
package unifi

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"time"
)

type Config struct {
	URL, Site, Username, Password string
	Standalone, Insecure          bool
}

// Client holds one controller session for sequential operations.
type Client struct {
	http       *http.Client
	root, csrf string
}

var identifier = regexp.MustCompile("^[a-zA-Z0-9_-]+$")

type HTTPError struct {
	Status       int
	Method, Path string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("%s %s: HTTP %d", e.Method, e.Path, e.Status) }

var ErrAuth = errors.New("login failed")
var ErrConfig = errors.New("invalid configuration")

func Login(ctx context.Context, cfg Config) (*Client, error) {
	u, err := url.Parse(cfg.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%w: UNIFI_URL must be an HTTPS origin such as https://gateway.example.com", ErrConfig)
	}
	if cfg.Username == "" || cfg.Password == "" {
		return nil, fmt.Errorf("%w: set UNIFI_USERNAME and UNIFI_PASSWORD", ErrConfig)
	}
	if cfg.Site == "" {
		cfg.Site = "default"
	}
	if !identifier.MatchString(cfg.Site) {
		return nil, fmt.Errorf("%w: invalid site name", ErrConfig)
	}
	jar, _ := cookiejar.New(nil)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: cfg.Insecure} // Explicit CLI opt-in for self-signed consoles.
	origin := "https://" + u.Host
	login, prefix := "/api/auth/login", "/proxy/network"
	if cfg.Standalone {
		login, prefix = "/api/login", ""
	}
	c := &Client{http: &http.Client{Transport: transport, Jar: jar, Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		root: origin + prefix + "/api/s/" + cfg.Site}
	_, err = c.request(ctx, "POST", origin+login, map[string]string{"username": cfg.Username, "password": cfg.Password}, true)
	if err != nil {
		return nil, fmt.Errorf("login: %w", err)
	}
	if len(jar.Cookies(&url.URL{Scheme: "https", Host: u.Host, Path: prefix + "/api/s/" + cfg.Site})) == 0 {
		return nil, fmt.Errorf("%w: no session cookie", ErrAuth)
	}
	return c, nil
}

func (c *Client) request(ctx context.Context, method, endpoint string, payload any, login bool) (json.RawMessage, error) {
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPError{resp.StatusCode, method, req.URL.Path}
	}
	if token := resp.Header.Get("X-CSRF-Token"); token != "" {
		c.csrf = token
	}
	if resp.StatusCode == 204 && method != "GET" {
		return json.RawMessage("[]"), nil
	}
	var envelope struct {
		Meta *struct{ RC, Msg string }
		Data json.RawMessage
	}
	const limit = 8 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit || json.Unmarshal(b, &envelope) != nil {
		return nil, errors.New("invalid or oversized controller response")
	}
	if envelope.Meta == nil {
		if login {
			return nil, nil
		} // UniFi OS sends the user object directly.
		return nil, errors.New("missing UniFi response metadata")
	}
	if envelope.Meta.RC != "ok" {
		if login {
			return nil, ErrAuth
		}
		return nil, fmt.Errorf("controller rejected %s %s: %q", method, req.URL.Path, envelope.Meta.Msg)
	}
	if len(envelope.Data) == 0 && method != "GET" {
		return json.RawMessage("[]"), nil
	}
	return envelope.Data, nil
}
