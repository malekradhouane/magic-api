package auth

import (
	"net/http"
	"testing"
)

func TestIsAllowedProvider(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		want bool
	}{
		{"google", true},
		{"Google", true},
		{"facebook", true},
		{" FACEBOOK ", true},
		{"github", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsAllowedProvider(tc.name); got != tc.want {
			t.Fatalf("IsAllowedProvider(%q)=%v want %v", tc.name, got, tc.want)
		}
	}
}

func TestNewSessionStore_ProductionCookieFlags(t *testing.T) {
	t.Parallel()
	store := newSessionStore("test-session-key-at-least-32-bytes!!", true)
	if store.Options.Path != "/" {
		t.Fatalf("Path=%q want /", store.Options.Path)
	}
	if !store.Options.HttpOnly {
		t.Fatal("HttpOnly should be true")
	}
	if !store.Options.Secure {
		t.Fatal("Secure should be true in production/HTTPS")
	}
	if store.Options.SameSite != http.SameSiteLaxMode {
		t.Fatalf("SameSite=%v want Lax", store.Options.SameSite)
	}
	if store.Options.MaxAge != maxAge {
		t.Fatalf("MaxAge=%d want %d", store.Options.MaxAge, maxAge)
	}
}

func TestNewSessionStore_LocalCookieFlags(t *testing.T) {
	t.Parallel()
	store := newSessionStore("test-session-key-at-least-32-bytes!!", false)
	if store.Options.Secure {
		t.Fatal("Secure should be false for local HTTP")
	}
	if store.Options.SameSite != http.SameSiteLaxMode {
		t.Fatalf("SameSite=%v want Lax", store.Options.SameSite)
	}
}

func TestUseSecureCookies(t *testing.T) {
	t.Setenv("ENVIRONMENT", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("GOOGLE_CALLBACK_URL", "")
	t.Setenv("FACEBOOK_CALLBACK_URL", "")
	if useSecureCookies() {
		t.Fatal("expected false with empty env")
	}

	t.Setenv("ENVIRONMENT", "production")
	if !useSecureCookies() {
		t.Fatal("expected true when ENVIRONMENT=production")
	}

	t.Setenv("ENVIRONMENT", "")
	t.Setenv("BASE_URL", "https://api.example.tn")
	if !useSecureCookies() {
		t.Fatal("expected true when BASE_URL is https")
	}

	t.Setenv("BASE_URL", "http://localhost:5002")
	t.Setenv("GOOGLE_CALLBACK_URL", "https://api.example.tn/api/auth/google/callback")
	if !useSecureCookies() {
		t.Fatal("expected true when Google callback is https")
	}
}
