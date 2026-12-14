// Package apidocs embarque la spécification OpenAPI de l'API REST.
//
// La spec est rédigée à la main : les handlers lisent du JSON peu typé, une
// génération par annotations serait moins exacte. Le test du paquet vérifie
// que chaque route /api enregistrée y est documentée, et inversement.
package apidocs

import (
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"
)

//go:embed openapi.yaml
var spec []byte

//go:embed guide.md
var guide []byte

// Spec renvoie la spécification OpenAPI brute (YAML).
func Spec() []byte {
	return spec
}

// Handler sert la spécification.
func Handler(c *gin.Context) {
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", spec)
}

// Guide renvoie le guide d'utilisation (Markdown) destiné aux scripts et aux
// assistants IA : comment écrire sources, objets et vues. Le serveur MCP sert
// le même texte.
func Guide() []byte {
	return guide
}

// GuideHandler sert le guide d'utilisation.
func GuideHandler(c *gin.Context) {
	c.Data(http.StatusOK, "text/markdown; charset=utf-8", guide)
}
