package middlewares

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"datalchemist/database"
	"datalchemist/models"
	"datalchemist/utils/token"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

var testDatabaseDir string

// La connexion gorm est un singleton : le premier chemin ouvert sert à tout le
// package, il doit donc survivre jusqu'au dernier test (un t.TempDir() serait
// supprimé à la fin du premier).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "datalchemist-middlewares")
	if err != nil {
		fmt.Println("create test database directory:", err)
		os.Exit(1)
	}
	testDatabaseDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func setupTokenDatabase(t *testing.T) {
	t.Helper()
	viper.Set("database", filepath.Join(testDatabaseDir, "test.sqlite"))
	viper.Set("session", 60)
	if err := database.Init(); err != nil {
		t.Fatalf("initialize database: %v", err)
	}
}

func addApiToken(t *testing.T, uid uint, scope string) string {
	t.Helper()
	plain, hash, prefix, err := token.GenerateApiToken()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := database.ApiTokenAdd(models.Api_tokens{User: uid, Name: scope, Hash: hash, Prefix: prefix, Scope: scope}); err != nil {
		t.Fatalf("add: %v", err)
	}
	return plain
}

func serve(r *gin.Engine, method, path, bearer string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	r.ServeHTTP(w, req)
	return w
}

func TestJwtAuthMiddlewareApiTokenScopes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setupTokenDatabase(t)
	read := addApiToken(t, 5, models.ApiTokenScopeRead)
	write := addApiToken(t, 5, models.ApiTokenScopeWrite)

	r := gin.New()
	r.Use(JwtAuthMiddleware())
	whoami := func(c *gin.Context) {
		uid, _ := token.ExtractTokenID(c)
		c.JSON(http.StatusOK, gin.H{"uid": uid})
	}
	r.GET("/api/thing", whoami)
	r.POST("/api/thing", whoami)

	for _, tc := range []struct {
		name, method, bearer string
		expected             int
	}{
		{"read token can read", http.MethodGet, read, http.StatusOK},
		{"read token cannot write", http.MethodPost, read, http.StatusForbidden},
		{"write token can read", http.MethodGet, write, http.StatusOK},
		{"write token can write", http.MethodPost, write, http.StatusOK},
		{"unknown token is rejected", http.MethodGet, token.ApiTokenPrefix + "unknown", http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := serve(r, tc.method, "/api/thing", tc.bearer)
			if w.Code != tc.expected {
				t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
			}
			if tc.expected == http.StatusOK && w.Body.String() != `{"uid":5}` {
				t.Fatalf("body = %s", w.Body.String())
			}
		})
	}
}

func TestSessionOnlyMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setupTokenDatabase(t)
	apiToken := addApiToken(t, 5, models.ApiTokenScopeWrite)
	session, err := token.GenerateToken(5)
	if err != nil {
		t.Fatalf("generate session: %v", err)
	}

	r := gin.New()
	r.Use(JwtAuthMiddleware())
	r.GET("/api/user/tokens", SessionOnlyMiddleware(), func(c *gin.Context) { c.Status(http.StatusNoContent) })

	if w := serve(r, http.MethodGet, "/api/user/tokens", apiToken); w.Code != http.StatusForbidden {
		t.Fatalf("api token: status = %d", w.Code)
	}
	if w := serve(r, http.MethodGet, "/api/user/tokens", session); w.Code != http.StatusNoContent {
		t.Fatalf("session: status = %d", w.Code)
	}
}
