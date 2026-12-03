package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/markbates/goth"
	"github.com/markbates/goth/gothic"

	"github.com/malekradhouane/magic/auth"
)

func TestOAuthSessionCookie_ProdFlagsAndRoundTrip(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Setenv("GOTH_SESSION_KEY", "test-session-key-at-least-32-bytes-long!!")
	t.Setenv("ENVIRONMENT", "production")
	t.Setenv("BASE_URL", "https://api.example.tn")
	t.Setenv("GOOGLE_CLIENT_ID", "google-id")
	t.Setenv("GOOGLE_CLIENT_SECRET", "google-secret")
	t.Setenv("GOOGLE_CALLBACK_URL", "https://api.example.tn/api/auth/google/callback")
	t.Setenv("FACEBOOK_CLIENT_ID", "facebook-id")
	t.Setenv("FACEBOOK_CLIENT_SECRET", "facebook-secret")
	t.Setenv("FACEBOOK_CALLBACK_URL", "https://api.example.tn/api/auth/facebook/callback")

	goth.ClearProviders()
	if err := auth.Init(); err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.GET("/api/auth/:provider", startAuth)
	r.GET("/api/auth/:provider/callback", completeAuth)

	for _, provider := range []string{"google", "facebook"} {
		provider := provider
		t.Run(provider, func(t *testing.T) {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/auth/"+provider, nil))
			resp := w.Result()
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusTemporaryRedirect && resp.StatusCode != http.StatusFound {
				t.Fatalf("start status=%d want 302/307", resp.StatusCode)
			}

			cookies := resp.Cookies()
			if len(cookies) == 0 {
				t.Fatal("missing Set-Cookie on OAuth start")
			}

			setCookie := resp.Header.Get("Set-Cookie")
			lower := strings.ToLower(setCookie)
			if !strings.Contains(lower, "httponly") {
				t.Fatalf("cookie missing HttpOnly: %s", setCookie)
			}
			if !strings.Contains(lower, "samesite=lax") {
				t.Fatalf("cookie missing SameSite=Lax: %s", setCookie)
			}
			if !strings.Contains(setCookie, "Secure") {
				t.Fatalf("cookie missing Secure in production mode: %s", setCookie)
			}
			if !strings.Contains(setCookie, "Path=/") {
				t.Fatalf("cookie missing Path=/: %s", setCookie)
			}

			loc := resp.Header.Get("Location")
			if loc == "" {
				t.Fatal("missing Location redirect to provider")
			}
			if provider == "google" && !strings.Contains(loc, "accounts.google.com") {
				t.Fatalf("expected Google auth URL, got %s", loc)
			}
			if provider == "facebook" && !strings.Contains(loc, "facebook.com") {
				t.Fatalf("expected Facebook auth URL, got %s", loc)
			}

			// httptest is HTTP, so cookiejar would drop Secure cookies. Forward them manually
			// the way a browser would over HTTPS in production.
			cbReq, err := http.NewRequest(http.MethodGet, "https://api.example.tn/api/auth/"+provider+"/callback?code=fake&state=fake", nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range cookies {
				cbReq.AddCookie(c)
			}

			callback := httptest.NewRecorder()
			r.ServeHTTP(callback, cbReq)
			cbResp := callback.Result()
			defer cbResp.Body.Close()

			redir := cbResp.Header.Get("Location")
			if strings.Contains(redir, "could not find a matching session") {
				t.Fatalf("session cookie not recognized on callback: %s", redir)
			}
			if redir == "" {
				t.Fatalf("expected redirect to frontend, status=%d", cbResp.StatusCode)
			}
		})
	}
}

func TestOAuthUnsupportedProvider(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("GOTH_SESSION_KEY", "test-session-key-at-least-32-bytes-long!!")
	goth.ClearProviders()
	if err := auth.Init(); err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.GET("/api/auth/:provider", startAuth)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/github", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400", w.Code)
	}
}

func startAuth(c *gin.Context) {
	provider := c.Param("provider")
	if !auth.IsAllowedProvider(provider) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported OAuth provider"})
		return
	}
	//nolint:staticcheck // SA1029
	c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), "provider", provider))
	gothic.BeginAuthHandler(c.Writer, c.Request)
}

func completeAuth(c *gin.Context) {
	provider := c.Param("provider")
	callbackPath := "http://localhost:3000/auth/callback"
	if !auth.IsAllowedProvider(provider) {
		c.Redirect(http.StatusTemporaryRedirect, callbackPath+"?error="+url.QueryEscape("unsupported OAuth provider"))
		return
	}
	//nolint:staticcheck // SA1029
	c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), "provider", provider))
	_, err := gothic.CompleteUserAuth(c.Writer, c.Request)
	if err != nil {
		c.Redirect(http.StatusTemporaryRedirect, callbackPath+"?error="+url.QueryEscape(err.Error()))
		return
	}
	c.Redirect(http.StatusTemporaryRedirect, callbackPath+"#ok")
}
