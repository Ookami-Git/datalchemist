package handlers

import (
	"datalchemist/database"
	"datalchemist/models"
	"datalchemist/utils/token"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

const apiTokenNameMaxLength = 100

// apiTokenView est un jeton tel que l'administration le liste : avec le nom de
// son propriétaire.
type apiTokenView struct {
	models.Api_tokens
	UserName string `json:"user_name"`
}

// ApiTokenList liste les jetons de l'utilisateur connecté.
func ApiTokenList(c *gin.Context) {
	uid, err := token.ExtractTokenID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	apiTokens, err := database.ApiTokensByUser(uid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, apiTokens)
}

// ApiTokenCreate crée un jeton pour l'utilisateur connecté. Le jeton en clair
// n'est renvoyé qu'ici : seule son empreinte est stockée.
func ApiTokenCreate(c *gin.Context) {
	uid, err := token.ExtractTokenID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var input models.ApiTokenInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "code": "invalid_payload"})
		return
	}

	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > apiTokenNameMaxLength {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required (100 characters max)", "code": "invalid_name"})
		return
	}
	if input.Scope != models.ApiTokenScopeRead && input.Scope != models.ApiTokenScopeWrite {
		c.JSON(http.StatusBadRequest, gin.H{"error": "scope must be read or write", "code": "invalid_scope"})
		return
	}
	if input.ExpiresAt != nil && !input.ExpiresAt.After(time.Now()) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "expiration date must be in the future", "code": "invalid_expiration"})
		return
	}

	plain, hash, prefix, err := token.GenerateApiToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var expiresAt *time.Time
	if input.ExpiresAt != nil {
		utc := input.ExpiresAt.UTC()
		expiresAt = &utc
	}

	apiToken, err := database.ApiTokenAdd(models.Api_tokens{
		User:      uid,
		Name:      name,
		Hash:      hash,
		Prefix:    prefix,
		Scope:     input.Scope,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	log.Printf("API token %d (%s) created for user %d", apiToken.ID, apiToken.Scope, uid)
	c.JSON(http.StatusCreated, gin.H{"token": plain, "api_token": apiToken})
}

// ApiTokenRevoke révoque un jeton de l'utilisateur connecté.
func ApiTokenRevoke(c *gin.Context) {
	uid, err := token.ExtractTokenID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	revokeApiToken(c, uid)
}

// ApiTokenListAll liste les jetons de tous les utilisateurs (administration).
func ApiTokenListAll(c *gin.Context) {
	apiTokens, err := database.ApiTokensAll()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	users, err := database.UsersGet()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	views := make([]apiTokenView, 0, len(apiTokens))
	for _, apiToken := range apiTokens {
		views = append(views, apiTokenView{Api_tokens: apiToken, UserName: users[apiToken.User].Name})
	}
	c.JSON(http.StatusOK, views)
}

// ApiTokenRevokeAny révoque n'importe quel jeton (administration).
func ApiTokenRevokeAny(c *gin.Context) {
	revokeApiToken(c, 0)
}

func revokeApiToken(c *gin.Context, owner uint) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	deleted, err := database.ApiTokenDelete(uint(id), owner)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if deleted == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "api token not found"})
		return
	}
	log.Printf("API token %d revoked", id)
	c.JSON(http.StatusOK, gin.H{"status": "OK"})
}
