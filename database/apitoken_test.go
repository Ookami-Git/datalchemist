package database

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"datalchemist/models"

	"github.com/spf13/viper"
)

func setupApiTokenDatabase(t *testing.T) {
	t.Helper()
	dbGorm = nil
	viper.Set("database", filepath.Join(t.TempDir(), "test.sqlite"))
	t.Cleanup(func() { dbGorm = nil })
	if err := Init(); err != nil {
		t.Fatalf("initialize database: %v", err)
	}
}

func TestApiTokenByHash(t *testing.T) {
	setupApiTokenDatabase(t)
	now := time.Now().UTC()
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	for _, apiToken := range []models.Api_tokens{
		{User: 1, Name: "never", Hash: "h-never", Prefix: "dla_never", Scope: models.ApiTokenScopeRead},
		{User: 1, Name: "future", Hash: "h-future", Prefix: "dla_futur", Scope: models.ApiTokenScopeWrite, ExpiresAt: &future},
		{User: 1, Name: "expired", Hash: "h-expired", Prefix: "dla_expir", Scope: models.ApiTokenScopeRead, ExpiresAt: &past},
	} {
		if _, err := ApiTokenAdd(apiToken); err != nil {
			t.Fatalf("add %s: %v", apiToken.Name, err)
		}
	}

	t.Run("a token without expiration is active and gets touched", func(t *testing.T) {
		apiToken, err := ApiTokenByHash("h-never", now)
		if err != nil {
			t.Fatalf("lookup: %v", err)
		}
		if apiToken.LastUsedAt == nil {
			t.Fatal("last_used_at must be set")
		}
		reloaded, _ := ApiTokensByUser(1)
		for _, r := range reloaded {
			if r.Name == "never" && r.LastUsedAt == nil {
				t.Fatal("last_used_at must be persisted")
			}
		}
	})

	t.Run("a token not yet expired is active", func(t *testing.T) {
		if _, err := ApiTokenByHash("h-future", now); err != nil {
			t.Fatalf("lookup: %v", err)
		}
	})

	t.Run("an expired token is rejected", func(t *testing.T) {
		if _, err := ApiTokenByHash("h-expired", now); !errors.Is(err, ErrApiTokenNotFound) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("an unknown token is rejected", func(t *testing.T) {
		if _, err := ApiTokenByHash("h-unknown", now); !errors.Is(err, ErrApiTokenNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestApiTokenDeleteRespectsOwner(t *testing.T) {
	setupApiTokenDatabase(t)
	apiToken, err := ApiTokenAdd(models.Api_tokens{User: 1, Name: "t", Hash: "h", Prefix: "p", Scope: models.ApiTokenScopeRead})
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	if deleted, err := ApiTokenDelete(apiToken.ID, 2); err != nil || deleted != 0 {
		t.Fatalf("another user must not revoke the token: deleted=%d err=%v", deleted, err)
	}
	if deleted, err := ApiTokenDelete(apiToken.ID, 1); err != nil || deleted != 1 {
		t.Fatalf("owner revoke: deleted=%d err=%v", deleted, err)
	}

	again, _ := ApiTokenAdd(models.Api_tokens{User: 1, Name: "t2", Hash: "h2", Prefix: "p", Scope: models.ApiTokenScopeRead})
	if deleted, err := ApiTokenDelete(again.ID, 0); err != nil || deleted != 1 {
		t.Fatalf("admin revoke: deleted=%d err=%v", deleted, err)
	}
}

func TestUserDeleteRevokesApiTokens(t *testing.T) {
	setupApiTokenDatabase(t)
	uid := UserAdd(models.Users{Name: "leaving", Type: "local"})
	if _, err := ApiTokenAdd(models.Api_tokens{User: uid, Name: "t", Hash: "h-leaving", Prefix: "p", Scope: models.ApiTokenScopeRead}); err != nil {
		t.Fatalf("add: %v", err)
	}

	if _, err := UserDelete(int(uid)); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if _, err := ApiTokenByHash("h-leaving", time.Now()); !errors.Is(err, ErrApiTokenNotFound) {
		t.Fatalf("token of a deleted user must be revoked, err = %v", err)
	}
}
