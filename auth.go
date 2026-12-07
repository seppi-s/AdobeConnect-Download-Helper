package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
)

const browserUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"

// ErrAuthRequired indicates the server refused access because no valid
// Adobe Connect session (login) was presented.
var ErrAuthRequired = errors.New("server requires login (no valid Adobe Connect session)")

type uaTransport struct{ base http.RoundTripper }

func (t uaTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.Header.Set("User-Agent", browserUA)
	return t.base.RoundTrip(r2)
}

// NewSessionClient returns an HTTP client with a cookie jar and a browser
// User-Agent, mirroring how a browser session behaves.
func NewSessionClient() (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Jar:       jar,
		Transport: uaTransport{http.DefaultTransport},
	}, nil
}

type loginResp struct {
	XMLName xml.Name `xml:"results"`
	Status  struct {
		Code    string `xml:"code,attr"`
		Invalid *struct {
			Field   string `xml:"field,attr"`
			Subcode string `xml:"subcode,attr"`
		} `xml:"invalid"`
	} `xml:"status"`
}

func parseLoginResponse(body []byte) error {
	var r loginResp
	if err := xml.Unmarshal(body, &r); err != nil {
		return fmt.Errorf("unexpected login response (not XML): %w", err)
	}
	if r.Status.Code == "ok" {
		return nil
	}
	if r.Status.Invalid != nil {
		return fmt.Errorf("login failed: status=%s field=%q subcode=%q (check username/password)",
			r.Status.Code, r.Status.Invalid.Field, r.Status.Invalid.Subcode)
	}
	return fmt.Errorf("login failed: status=%q", r.Status.Code)
}

// Login authenticates against the Adobe Connect server via the XML API and
// stores the resulting BREEZESESSION cookie in the client's cookie jar.
func Login(client *http.Client, base, user, pass string) error {
	endpoint := base + "/api/xml?action=login&login=" + url.QueryEscape(user) +
		"&password=" + url.QueryEscape(pass)
	req, err := http.NewRequest(http.MethodPost, endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("login request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return err
	}
	if err := parseLoginResponse(body); err != nil {
		return err
	}
	if !hasSessionCookie(client, base) {
		return errors.New("login succeeded but the server returned no BREEZESESSION cookie")
	}
	return nil
}

// SetSessionCookie installs a previously obtained BREEZESESSION value into
// the client's cookie jar.
func SetSessionCookie(client *http.Client, base, value string) error {
	u, err := url.Parse(base)
	if err != nil {
		return err
	}
	client.Jar.SetCookies(u, []*http.Cookie{{
		Name:  "BREEZESESSION",
		Value: value,
		Path:  "/",
	}})
	return nil
}

func hasSessionCookie(client *http.Client, base string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	for _, c := range client.Jar.Cookies(u) {
		if c.Name == "BREEZESESSION" && c.Value != "" {
			return true
		}
	}
	return false
}

// sessionValue returns the current BREEZESESSION cookie value, if any.
func sessionValue(client *http.Client, base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	for _, c := range client.Jar.Cookies(u) {
		if c.Name == "BREEZESESSION" {
			return c.Value
		}
	}
	return ""
}

func normalizeSessionInput(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "BREEZESESSION=")
	if i := strings.IndexAny(s, ";&"); i >= 0 {
		s = s[:i]
	}
	return s
}
