package middlewares

import (
	"net/http"
	"strings"

	"datalchemist/controllers"
	"datalchemist/models"
	"datalchemist/utils/token"

	"github.com/gin-gonic/gin"
)

// JwtAuthMiddleware authentifie la requête par session (cookie ou JWT) ou par
// jeton API (Authorization: Bearer dla_...). Un jeton en lecture seule ne
// passe que les requêtes sans effet.
func JwtAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		uid, apiToken, err := token.Authenticate(c)
		if err != nil {
			c.String(http.StatusUnauthorized, "Unauthorized")
			c.Abort()
			return
		}
		if apiToken != nil && apiToken.Scope != models.ApiTokenScopeWrite && !isSafeMethod(c.Request.Method) {
			c.JSON(http.StatusForbidden, gin.H{"error": "read-only api token", "code": "token_read_only"})
			c.Abort()
			return
		}
		token.SetAuth(c, uid, apiToken)
		c.Next()
	}
}

// SessionOnlyMiddleware réserve une route à une session ouverte dans
// l'interface : un jeton API ne peut ni gérer les jetons ni changer le mot de
// passe, sans quoi une fuite suffirait à prendre le contrôle du compte.
func SessionOnlyMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if token.RequestApiToken(c) != nil {
			c.JSON(http.StatusForbidden, gin.H{"error": "not allowed with an api token", "code": "session_required"})
			c.Abort()
			return
		}
		c.Next()
	}
}

func isSafeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func AdminMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !controllers.AdminUser(c) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden"})
			c.Abort()
			return
		}
		c.Next()
	}
}

func AclViewMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if controllers.AdminUser(c) {
			c.Next()
			return
		}
		if !controllers.AclView(c) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden"})
			c.Abort()
			return
		}
		c.Next()
	}
}

// contentPrefixes sont les routes dont une écriture réussie modifie le contenu
// synchronisable (sources, objets, vues, secrets, import d'archive).
var contentPrefixes = []string{"/api/source", "/api/item", "/api/view", "/api/secret", "/api/import/apply"}

// ContentChangeNotifier appelle notify après toute requête d'écriture réussie
// sur le contenu. Le connecteur Git s'en sert pour synchroniser sans attendre
// le prochain polling ; il n'a pas à connaître chaque handler.
func ContentChangeNotifier(notify func()) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if c.Request.Method == http.MethodGet || c.Writer.Status() >= 400 {
			return
		}
		path := c.Request.URL.Path
		for _, prefix := range contentPrefixes {
			if path == prefix || strings.HasPrefix(path, prefix+"/") || strings.HasPrefix(path, prefix+"s") {
				notify()
				return
			}
		}
	}
}
