package main

import (
	"strings"
	"testing"
)

func TestParseLoginResponseOK(t *testing.T) {
	body := []byte(`<?xml version="1.0" encoding="utf-8"?><results><status code="ok"/></results>`)
	if err := parseLoginResponse(body); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseLoginResponseInvalid(t *testing.T) {
	body := []byte(`<?xml version="1.0" encoding="utf-8"?><results><status code="invalid"><invalid field="password" type="permission" subcode="denied"/></status></results>`)
	err := parseLoginResponse(body)
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"password", "denied"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %q", err, want)
		}
	}
}

func TestParseLoginResponseGarbage(t *testing.T) {
	if err := parseLoginResponse([]byte("<html>login page</html>")); err == nil {
		t.Fatal("expected error for non-results XML")
	}
}

func TestNormalizeSessionInput(t *testing.T) {
	tests := []struct{ in, want string }{
		{"abc123", "abc123"},
		{"BREEZESESSION=abc123", "abc123"},
		{"BREEZESESSION=abc123; Path=/", "abc123"},
		{"  spaced  ", "spaced"},
	}
	for _, tt := range tests {
		if got := normalizeSessionInput(tt.in); got != tt.want {
			t.Errorf("normalizeSessionInput(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSessionCookieRoundTrip(t *testing.T) {
	client, err := NewSessionClient()
	if err != nil {
		t.Fatal(err)
	}
	base := "https://meet9.myparseh.com"
	if hasSessionCookie(client, base) {
		t.Fatal("fresh client should have no session cookie")
	}
	if err := SetSessionCookie(client, base, "tok42"); err != nil {
		t.Fatal(err)
	}
	if !hasSessionCookie(client, base) {
		t.Fatal("session cookie should be set")
	}
	if got := sessionValue(client, base); got != "tok42" {
		t.Errorf("sessionValue = %q, want tok42", got)
	}
}
