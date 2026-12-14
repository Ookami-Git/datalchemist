package token

import (
	"crypto/rand"
	"crypto/sha256"
	"datalchemist/database"
	"datalchemist/models"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ApiTokenPrefix distingue un jeton API d'un JWT de session, et le rend
// repérable par les scanners de secrets s'il fuit dans un dépôt.
const ApiTokenPrefix = "dla_"

// apiTokenDisplayLength est la partie du jeton gardée en clair pour que
// l'utilisateur reconnaisse ses jetons dans la liste.
const apiTokenDisplayLength = len(ApiTokenPrefix) + 8

// Clés du contexte gin posées par l'authentification.
const (
	ContextUserID   = "auth_user_id"
	ContextApiToken = "auth_api_token"
)

var errNoToken = errors.New("no token")

// GenerateApiToken tire un jeton aléatoire (256 bits) et renvoie le jeton en
// clair, son empreinte à stocker et le préfixe affichable.
func GenerateApiToken() (plain string, hash string, prefix string, err error) {
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return "", "", "", err
	}
	plain = ApiTokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	return plain, HashApiToken(plain), plain[:apiTokenDisplayLength], nil
}

// HashApiToken renvoie l'empreinte stockée d'un jeton. Un SHA-256 suffit : le
// jeton porte 256 bits d'aléa, il n'y a rien à protéger d'une attaque par
// dictionnaire comme pour un mot de passe.
func HashApiToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// IsApiToken indique si la chaîne a la forme d'un jeton API.
func IsApiToken(raw string) bool {
	return strings.HasPrefix(raw, ApiTokenPrefix)
}

// Authenticate identifie l'appelant, par JWT de session ou par jeton API. Le
// jeton API renvoyé est nil pour une session.
func Authenticate(c *gin.Context) (uint, *models.Api_tokens, error) {
	raw := ExtractToken(c)
	if raw == "" {
		return 0, nil, errNoToken
	}
	if IsApiToken(raw) {
		apiToken, err := database.ApiTokenByHash(HashApiToken(raw), time.Now())
		if err != nil {
			return 0, nil, err
		}
		return apiToken.User, &apiToken, nil
	}
	uid, err := jwtUserID(raw)
	return uid, nil, err
}

// SetAuth mémorise l'appelant dans le contexte, pour que les handlers n'aient
// pas à le résoudre une seconde fois.
func SetAuth(c *gin.Context, uid uint, apiToken *models.Api_tokens) {
	c.Set(ContextUserID, uid)
	if apiToken != nil {
		c.Set(ContextApiToken, apiToken)
	}
}

// RequestApiToken renvoie le jeton API de la requête, nil pour une session.
func RequestApiToken(c *gin.Context) *models.Api_tokens {
	if value, ok := c.Get(ContextApiToken); ok {
		if apiToken, ok := value.(*models.Api_tokens); ok {
			return apiToken
		}
	}
	if _, ok := c.Get(ContextUserID); ok {
		return nil
	}
	_, apiToken, _ := Authenticate(c)
	return apiToken
}
