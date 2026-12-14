package controllers

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"datalchemist/database"
	"datalchemist/models"
	"datalchemist/utils/gitlabauth"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

func newContext(t *testing.T, method, target string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(method, target, nil)
	return c, recorder
}

func TestAppBaseHandlesSubPath(t *testing.T) {
	for _, tc := range []struct{ path, route, want string }{
		{"/api/auth/gitlab", gitlabLoginRoute, "/"},
		{"/api/auth/gitlab/callback", gitlabCallbackRoute, "/"},
		{"/datalchemist/api/auth/gitlab/callback", gitlabCallbackRoute, "/datalchemist/"},
	} {
		c, _ := newContext(t, "GET", "http://example.test"+tc.path)
		if got := appBase(c, tc.route); got != tc.want {
			t.Fatalf("appBase(%q) = %q, attendu %q", tc.path, got, tc.want)
		}
	}
}

func TestCallbackURLFollowsTheProxyScheme(t *testing.T) {
	c, _ := newContext(t, "GET", "http://example.test/datalchemist/api/auth/gitlab")
	c.Request.Header.Set("X-Forwarded-Proto", "https, http")
	base := appBase(c, gitlabLoginRoute)
	want := "https://example.test/datalchemist/api/auth/gitlab/callback"
	if got := callbackURL(c, base); got != want {
		t.Fatalf("callbackURL = %q, attendu %q", got, want)
	}

	plain, _ := newContext(t, "GET", "http://example.test/api/auth/gitlab")
	if got := callbackURL(plain, appBase(plain, gitlabLoginRoute)); got != "http://example.test/api/auth/gitlab/callback" {
		t.Fatalf("callbackURL sans proxy = %q", got)
	}
}

func TestTakeOauthCookieReadsAndClears(t *testing.T) {
	c, recorder := newContext(t, "GET", "http://example.test/api/auth/gitlab/callback")
	c.Request.AddCookie(&http.Cookie{Name: oauthCookie, Value: "the-state:the-verifier"})

	state, verifier := takeOauthCookie(c, "/")
	if state != "the-state" || verifier != "the-verifier" {
		t.Fatalf("cookie mal lu : %q %q", state, verifier)
	}
	if !strings.Contains(recorder.Header().Get("Set-Cookie"), oauthCookie+"=;") {
		t.Fatalf("le cookie doit être effacé : %q", recorder.Header().Get("Set-Cookie"))
	}

	// Un cookie absent ou mal formé ne doit pas produire de state exploitable.
	empty, _ := newContext(t, "GET", "http://example.test/api/auth/gitlab/callback")
	if state, _ := takeOauthCookie(empty, "/"); state != "" {
		t.Fatalf("state inattendu sans cookie : %q", state)
	}
	malformed, _ := newContext(t, "GET", "http://example.test/api/auth/gitlab/callback")
	malformed.Request.AddCookie(&http.Cookie{Name: oauthCookie, Value: "sans-separateur"})
	if state, _ := takeOauthCookie(malformed, "/"); state != "" {
		t.Fatalf("state inattendu sur cookie mal formé : %q", state)
	}
}

func TestGitlabCallbackRefusesMismatchedState(t *testing.T) {
	c, recorder := newContext(t, "GET", "http://example.test/api/auth/gitlab/callback?code=abc&state=autre")
	c.Request.AddCookie(&http.Cookie{Name: oauthCookie, Value: "the-state:the-verifier"})

	GitlabCallback(c)

	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d", recorder.Code)
	}
	location := recorder.Header().Get("Location")
	if !strings.HasPrefix(location, "/#/login?error=") {
		t.Fatalf("redirection inattendue : %q", location)
	}
	if strings.Contains(recorder.Header().Get("Set-Cookie"), "token=") {
		t.Fatal("aucune session ne doit être émise")
	}
}

func TestGitlabLoginRefusesWhenConnectorIsOff(t *testing.T) {
	gitlabauth.Default = gitlabauth.NewService()
	c, recorder := newContext(t, "GET", "http://example.test/api/auth/gitlab")

	GitlabLogin(c)

	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d", recorder.Code)
	}
	if location := recorder.Header().Get("Location"); !strings.HasPrefix(location, "/#/login?error=") {
		t.Fatalf("redirection inattendue : %q", location)
	}
}

// Un compte servi par un connecteur externe ne doit pas pouvoir se connecter
// par le formulaire : avant l'ajout du connecteur, un type inconnu passait
// entre les deux branches et repartait avec une session.
func TestLoginCheckRefusesPasswordForExternalAccount(t *testing.T) {
	viper.Set("database", filepath.Join(t.TempDir(), "test.sqlite"))
	if err := database.Init(); err != nil {
		t.Fatalf("initialize database: %v", err)
	}
	if id := database.UserAdd(models.Users{Name: "chloe", Type: gitlabauth.UserType}); id == 0 {
		t.Fatal("create gitlab user")
	}

	if _, err := LoginCheck("chloe", "n-importe-quoi"); err == nil {
		t.Fatal("un compte GitLab ne doit pas accepter de mot de passe")
	}
}
