package controllers

import (
	"crypto/tls"
	"net/http"
	"strings"
	"testing"
)

func TestSecureCookieFollowsTheBrowserScheme(t *testing.T) {
	plain, _ := newContext(t, "GET", "http://example.test/api/auth/logout")
	if secureCookie(plain) {
		t.Fatal("en HTTP simple, le cookie ne doit pas être Secure : le navigateur ne le renverrait pas")
	}

	// TLS terminé par un proxy : c'est X-Forwarded-Proto qui dit ce que voit le navigateur.
	for _, forwarded := range []string{"https", "HTTPS", "https, http"} {
		proxied, _ := newContext(t, "GET", "http://example.test/api/auth/logout")
		proxied.Request.Header.Set("X-Forwarded-Proto", forwarded)
		if !secureCookie(proxied) {
			t.Fatalf("X-Forwarded-Proto %q : cookie Secure attendu", forwarded)
		}
	}

	direct, _ := newContext(t, "GET", "https://example.test/api/auth/logout")
	direct.Request.TLS = &tls.ConnectionState{}
	if !secureCookie(direct) {
		t.Fatal("en TLS direct, cookie Secure attendu")
	}

	downgraded, _ := newContext(t, "GET", "http://example.test/api/auth/logout")
	downgraded.Request.Header.Set("X-Forwarded-Proto", "http")
	if secureCookie(downgraded) {
		t.Fatal("X-Forwarded-Proto http : le cookie ne doit pas être Secure")
	}
}

// Les cookies de session et d'aller-retour OAuth portent Secure en HTTPS, et
// pas en HTTP.
func TestCookiesCarrySecureOnlyOverHTTPS(t *testing.T) {
	emit := map[string]func(https bool) string{
		"logout": func(https bool) string {
			c, recorder := newContext(t, "GET", "http://example.test/api/auth/logout")
			if https {
				c.Request.Header.Set("X-Forwarded-Proto", "https")
			}
			Logout(c)
			return recorder.Header().Get("Set-Cookie")
		},
		"oauth": func(https bool) string {
			c, recorder := newContext(t, "GET", "http://example.test/api/auth/gitlab/callback")
			c.Request.AddCookie(&http.Cookie{Name: oauthCookie, Value: "the-state:the-verifier"})
			if https {
				c.Request.Header.Set("X-Forwarded-Proto", "https")
			}
			takeOauthCookie(c, "/")
			return recorder.Header().Get("Set-Cookie")
		},
	}
	for name, cookie := range emit {
		if header := cookie(true); !strings.Contains(header, "Secure") || !strings.Contains(header, "HttpOnly") {
			t.Errorf("%s en HTTPS : Secure et HttpOnly attendus, obtenu %q", name, header)
		}
		if header := cookie(false); strings.Contains(header, "Secure") || !strings.Contains(header, "HttpOnly") {
			t.Errorf("%s en HTTP : HttpOnly sans Secure attendu, obtenu %q", name, header)
		}
	}
}
