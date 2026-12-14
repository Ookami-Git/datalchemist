package token

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"datalchemist/database"
	"datalchemist/models"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

func TestGenerateApiToken(t *testing.T) {
	plain, hash, prefix, err := GenerateApiToken()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !IsApiToken(plain) || len(plain) != len(ApiTokenPrefix)+43 {
		t.Fatalf("unexpected token %q", plain)
	}
	if hash != HashApiToken(plain) || strings.Contains(hash, plain) {
		t.Fatalf("unexpected hash %q", hash)
	}
	if !strings.HasPrefix(plain, prefix) || len(prefix) != apiTokenDisplayLength {
		t.Fatalf("unexpected prefix %q", prefix)
	}
	other, _, _, _ := GenerateApiToken()
	if other == plain {
		t.Fatal("two tokens must differ")
	}
}

func bearerContext(raw string) *gin.Context {
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = req
	return c
}

func TestAuthenticateWithApiToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setupDatabase(t)

	plain, hash, prefix, err := GenerateApiToken()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := database.ApiTokenAdd(models.Api_tokens{User: 7, Name: "ci", Hash: hash, Prefix: prefix, Scope: models.ApiTokenScopeRead}); err != nil {
		t.Fatalf("add: %v", err)
	}

	uid, apiToken, err := Authenticate(bearerContext(plain))
	if err != nil || uid != 7 || apiToken == nil || apiToken.Scope != models.ApiTokenScopeRead {
		t.Fatalf("uid=%d token=%v err=%v", uid, apiToken, err)
	}
	if id, err := ExtractTokenID(bearerContext(plain)); err != nil || id != 7 {
		t.Fatalf("ExtractTokenID = %d, %v", id, err)
	}

	if _, _, err := Authenticate(bearerContext(plain + "x")); err == nil {
		t.Fatal("a tampered token must be rejected")
	}

	expiredPlain, expiredHash, _, _ := GenerateApiToken()
	past := time.Now().Add(-time.Minute)
	database.ApiTokenAdd(models.Api_tokens{User: 7, Name: "old", Hash: expiredHash, Prefix: "p", Scope: models.ApiTokenScopeRead, ExpiresAt: &past})
	if err := TokenValid(bearerContext(expiredPlain)); err == nil {
		t.Fatal("an expired token must be rejected")
	}
}

func TestAuthenticateWithSessionHasNoApiToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setupDatabase(t)
	viper.Set("session", 60)
	session, err := GenerateToken(3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	uid, apiToken, err := Authenticate(bearerContext(session))
	if err != nil || uid != 3 || apiToken != nil {
		t.Fatalf("uid=%d token=%v err=%v", uid, apiToken, err)
	}
	if RequestApiToken(bearerContext(session)) != nil {
		t.Fatal("a session is not an api token")
	}
}

func TestExtractTokenIDReadsContext(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)
	SetAuth(c, 12, nil)
	if uid, err := ExtractTokenID(c); err != nil || uid != 12 {
		t.Fatalf("uid=%d err=%v", uid, err)
	}
}
