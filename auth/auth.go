package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"github.com/malekradhouane/magic/pkg/secret"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/gorilla/sessions"
	"github.com/markbates/goth"
	"github.com/markbates/goth/gothic"
	"github.com/markbates/goth/providers/facebook"
	"github.com/markbates/goth/providers/google"
)

const (
	maxAge = 86400 * 30 // 30 days
)

// AllowedProviders is the set of OAuth providers exposed by /api/auth/:provider.
var AllowedProviders = map[string]struct{}{
	"google":   {},
	"facebook": {},
}

// IsAllowedProvider reports whether name is a configured OAuth provider route.
func IsAllowedProvider(name string) bool {
	_, ok := AllowedProviders[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

// useSecureCookies is true when traffic is expected over HTTPS.
// ENVIRONMENT=production alone is brittle (often left empty in deploy templates);
// also honour BASE_URL / callback URLs that are already https.
func useSecureCookies() bool {
	if strings.EqualFold(os.Getenv("ENVIRONMENT"), "production") {
		return true
	}
	for _, key := range []string{"BASE_URL", "GOOGLE_CALLBACK_URL", "FACEBOOK_CALLBACK_URL"} {
		if strings.HasPrefix(strings.ToLower(os.Getenv(key)), "https://") {
			return true
		}
	}
	return false
}

// newSessionStore builds the cookie store Goth uses for CSRF/state between
// /auth/:provider and /auth/:provider/callback. Wrong attributes here are the
// usual cause of "could not find a matching session for this request" in prod.
func newSessionStore(sessionKey string, secure bool) *sessions.CookieStore {
	store := sessions.NewCookieStore([]byte(sessionKey))
	store.MaxAge(maxAge)
	store.Options.Path = "/"
	store.Options.HttpOnly = true
	store.Options.Secure = secure
	// Lax: cookie is sent on the top-level GET back from Google/Facebook.
	store.Options.SameSite = http.SameSiteLaxMode
	return store
}

// Init sets up the Goth authentication providers and session store.
func Init() error {
	sessionKey := os.Getenv("GOTH_SESSION_KEY")
	if !secret.ValidSigningKey(sessionKey) {
		if sessionKey != "" || useSecureCookies() || strings.EqualFold(os.Getenv("MODE"), "prod") {
			return errors.New("GOTH_SESSION_KEY must be a non-example secret of at least 32 bytes")
		}
		var ephemeral [32]byte
		rand.Read(ephemeral[:])
		sessionKey = base64.RawStdEncoding.EncodeToString(ephemeral[:])
	}
	secure := useSecureCookies()
	gothic.Store = newSessionStore(sessionKey, secure)
	if secure {
		log.Println("Goth OAuth cookies: Secure=true SameSite=Lax Path=/")
	} else {
		log.Println("Goth OAuth cookies: Secure=false (HTTP / local). Set ENVIRONMENT=production or https BASE_URL/callback for prod.")
	}

	providers := make([]goth.Provider, 0, 2)

	googleClientID := os.Getenv("GOOGLE_CLIENT_ID")
	googleClientSecret := os.Getenv("GOOGLE_CLIENT_SECRET")
	googleCallbackURL := os.Getenv("GOOGLE_CALLBACK_URL")
	if googleClientID != "" && googleClientSecret != "" && googleCallbackURL != "" {
		providers = append(providers, google.New(googleClientID, googleClientSecret, googleCallbackURL))
	} else {
		log.Println("WARNING: Missing Google OAuth environment variables (GOOGLE_CLIENT_ID/SECRET/CALLBACK_URL)!")
	}

	facebookClientID := os.Getenv("FACEBOOK_CLIENT_ID")
	facebookClientSecret := os.Getenv("FACEBOOK_CLIENT_SECRET")
	facebookCallbackURL := os.Getenv("FACEBOOK_CALLBACK_URL")
	if facebookClientID != "" && facebookClientSecret != "" && facebookCallbackURL != "" {
		providers = append(providers, facebook.New(facebookClientID, facebookClientSecret, facebookCallbackURL, "email", "public_profile"))
	} else {
		log.Println("WARNING: Missing Facebook OAuth environment variables (FACEBOOK_CLIENT_ID/SECRET/CALLBACK_URL) — Facebook login disabled.")
	}

	if len(providers) == 0 {
		log.Println("WARNING: No OAuth providers configured!")
		return nil
	}
	goth.UseProviders(providers...)
	return nil
}
