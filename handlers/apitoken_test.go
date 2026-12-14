package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"datalchemist/database"
	"datalchemist/models"
	"datalchemist/utils/token"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

func newApiTokenRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	setupTestDatabase(t)
	viper.Set("session", 60)

	r := gin.New()
	r.GET("/user/tokens", ApiTokenList)
	r.POST("/user/tokens", ApiTokenCreate)
	r.DELETE("/user/tokens/:id", ApiTokenRevoke)
	r.GET("/tokens", ApiTokenListAll)
	r.DELETE("/tokens/:id", ApiTokenRevokeAny)
	return r
}

func sessionFor(t *testing.T, name string) (uint, string) {
	t.Helper()
	uid := database.UserAdd(models.Users{Name: name, Type: "local"})
	// La base est partagée par le package : setup_test attend qu'elle soit vide.
	t.Cleanup(func() { database.UserDelete(int(uid)) })
	jwt, err := token.GenerateToken(uid)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	return uid, jwt
}

type createdApiToken struct {
	Token    string            `json:"token"`
	ApiToken models.Api_tokens `json:"api_token"`
}

func TestApiTokenCreateValidation(t *testing.T) {
	r := newApiTokenRouter(t)
	_, jwt := sessionFor(t, "token-validation")
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)

	for _, tc := range []struct{ name, body, code string }{
		{"name is required", `{"name":"  ","scope":"read"}`, "invalid_name"},
		{"name is bounded", `{"name":"` + strings.Repeat("a", 101) + `","scope":"read"}`, "invalid_name"},
		{"scope is checked", `{"name":"ci","scope":"admin"}`, "invalid_scope"},
		{"expiration is in the future", `{"name":"ci","scope":"read","expires_at":"` + past + `"}`, "invalid_expiration"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := call(t, r, http.MethodPost, "/user/tokens", jwt, tc.body)
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), tc.code) {
				t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestApiTokenLifecycle(t *testing.T) {
	r := newApiTokenRouter(t)
	owner, ownerJwt := sessionFor(t, "token-owner")
	_, otherJwt := sessionFor(t, "token-other")
	future := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)

	w := call(t, r, http.MethodPost, "/user/tokens", ownerJwt, `{"name":"ci","scope":"write","expires_at":"`+future+`"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: status = %d, body = %s", w.Code, w.Body.String())
	}
	var created createdApiToken
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !token.IsApiToken(created.Token) || created.ApiToken.User != owner || created.ApiToken.ExpiresAt == nil {
		t.Fatalf("unexpected creation: %+v", created)
	}

	t.Run("the list never exposes the secret", func(t *testing.T) {
		w := call(t, r, http.MethodGet, "/user/tokens", ownerJwt, "")
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), created.Token) ||
			strings.Contains(w.Body.String(), token.HashApiToken(created.Token)) {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), created.ApiToken.Prefix) {
			t.Fatalf("the prefix must be listed: %s", w.Body.String())
		}
	})

	t.Run("another user neither sees nor revokes it", func(t *testing.T) {
		w := call(t, r, http.MethodGet, "/user/tokens", otherJwt, "")
		if w.Body.String() != "[]" {
			t.Fatalf("body = %s", w.Body.String())
		}
		w = call(t, r, http.MethodDelete, "/user/tokens/"+itoa(created.ApiToken.ID), otherJwt, "")
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d", w.Code)
		}
	})

	t.Run("the administration lists it with its owner", func(t *testing.T) {
		w := call(t, r, http.MethodGet, "/tokens", ownerJwt, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"user_name":"token-owner"`) {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
	})

	t.Run("the owner revokes it", func(t *testing.T) {
		w := call(t, r, http.MethodDelete, "/user/tokens/"+itoa(created.ApiToken.ID), ownerJwt, "")
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d", w.Code)
		}
		if _, err := database.ApiTokenByHash(token.HashApiToken(created.Token), time.Now()); err == nil {
			t.Fatal("a revoked token must no longer authenticate")
		}
	})
}

func itoa(id uint) string {
	b, _ := json.Marshal(id)
	return string(b)
}
