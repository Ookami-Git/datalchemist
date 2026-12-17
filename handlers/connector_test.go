package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func connectorRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/connector/git", ConnectorGitGet)
	r.GET("/api/connector/git/conflict/:kind/:id", ConnectorGitConflict)
	r.POST("/api/connector/git/conflict/:kind/:id/resolve", ConnectorGitResolve)
	r.POST("/api/connector/git/sync", ConnectorGitSync)
	r.POST("/api/webhook/git", ConnectorGitWebhook)
	return r
}

// La configuration renvoyée ne doit jamais contenir d'identifiant, seulement
// leur présence.
func TestConnectorGitGetExposesNoCredential(t *testing.T) {
	setupTestDatabase(t)
	r := connectorRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/connector/git", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body := w.Body.String()
	for _, forbidden := range []string{`"token":`, `"passphrase":`, `"webhook_secret":`} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("response exposes %s: %s", forbidden, body)
		}
	}
	for _, expected := range []string{`"has_token"`, `"has_passphrase"`, `"conflicts"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("response lacks %s: %s", expected, body)
		}
	}
}

func TestConnectorGitValidatesConflictTargets(t *testing.T) {
	setupTestDatabase(t)
	r := connectorRouter()
	for _, path := range []string{"/api/connector/git/conflict/user/1", "/api/connector/git/conflict/source/0", "/api/connector/git/conflict/source/abc"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s answered %d, want 400", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/connector/git/conflict/source/7", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown conflict answered %d, want 404", w.Code)
	}
}

func TestConnectorGitSyncRequiresEnabledConnector(t *testing.T) {
	setupTestDatabase(t)
	r := connectorRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/connector/git/sync", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("sync while disabled answered %d, want 400", w.Code)
	}
}

func TestConnectorGitWebhookRejectsUnsignedCalls(t *testing.T) {
	setupTestDatabase(t)
	r := connectorRouter()
	w := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/webhook/git", strings.NewReader(`{"ref":"refs/heads/main"}`))
	request.Header.Set("X-Gitlab-Token", "anything")
	r.ServeHTTP(w, request)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned webhook answered %d, want 401", w.Code)
	}
}

func gitlabRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/connector/gitlab", ConnectorGitlabGet)
	r.POST("/api/connector/gitlab/enable", ConnectorGitlabEnable)
	r.GET("/api/group/links", GroupLinksAll)
	r.GET("/api/group/:id/links", GroupLinksGet)
	r.POST("/api/group/:id/links", GroupLinkAdd)
	r.DELETE("/api/group/:id/links/:lid", GroupLinkDelete)
	return r
}

// Le secret d'application ne doit jamais sortir, seulement sa présence.
func TestConnectorGitlabGetExposesNoClientSecret(t *testing.T) {
	setupTestDatabase(t)
	r := gitlabRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/connector/gitlab", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, `"client_secret"`) {
		t.Fatalf("response exposes the client secret: %s", body)
	}
	for _, expected := range []string{`"has_client_secret"`, `"mapped_groups"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("response lacks %s: %s", expected, body)
		}
	}
}

func TestConnectorGitlabEnableRequiresConfiguration(t *testing.T) {
	setupTestDatabase(t)
	r := gitlabRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/connector/gitlab/enable", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("enable while unconfigured answered %d, want 400", w.Code)
	}
}

func TestGroupLinksEndpointsValidateTheirTargets(t *testing.T) {
	setupTestDatabase(t)
	r := gitlabRouter()

	// Groupe absent, connecteur inconnu, corps vide : autant de refus.
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/group/abc/links", ""},
		{http.MethodGet, "/api/group/1/links?connector=saml", ""},
		{http.MethodPost, "/api/group/1/links", `{}`},
		{http.MethodPost, "/api/group/999/links", `{"external_path":"datalchemist"}`},
	} {
		w := httptest.NewRecorder()
		request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		request.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, request)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s %s answered %d, want 400 (%s)", tc.method, tc.path, w.Code, w.Body.String())
		}
	}

	// Le groupe administrateur existe toujours : on y accroche un lien, puis on
	// le retire.
	w := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/group/1/links", strings.NewReader(`{"external_id":"45","external_path":"datalchemist/core"}`))
	request.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, request)
	if w.Code != http.StatusOK {
		t.Fatalf("add link answered %d: %s", w.Code, w.Body.String())
	}
	var created struct {
		ID uint `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.ID == 0 {
		t.Fatalf("réponse inattendue : %s (%v)", w.Body.String(), err)
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/group/links", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "datalchemist/core") {
		t.Fatalf("liste des liens inattendue : %d %s", w.Code, w.Body.String())
	}

	// Un lien LDAP (le DN du groupe) vit à part de ceux de GitLab.
	const dn = "cn=core,ou=groups,dc=example,dc=com"
	w = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/api/group/1/links?connector=ldap", strings.NewReader(`{"external_path":"`+dn+`"}`))
	request.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, request)
	var ldapLink struct {
		ID        uint   `json:"id"`
		Connector string `json:"connector"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &ldapLink); err != nil || w.Code != http.StatusOK || ldapLink.Connector != "ldap" {
		t.Fatalf("add ldap link answered %d: %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/group/links", nil))
	if strings.Contains(w.Body.String(), dn) {
		t.Fatalf("le lien LDAP apparaît parmi ceux de GitLab : %s", w.Body.String())
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/group/1/links?connector=ldap", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), dn) || strings.Contains(w.Body.String(), "datalchemist/core") {
		t.Fatalf("liens LDAP inattendus : %d %s", w.Code, w.Body.String())
	}
	// Un lien ne se retire que par son connecteur.
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/group/1/links/%d", ldapLink.ID), nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("delete ldap link through gitlab answered %d, want 404", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/group/1/links/%d?connector=ldap", ldapLink.ID), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("delete ldap link answered %d: %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/group/1/links/%d", created.ID), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("delete link answered %d: %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/group/1/links/%d", created.ID), nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("delete twice answered %d, want 404", w.Code)
	}
}
