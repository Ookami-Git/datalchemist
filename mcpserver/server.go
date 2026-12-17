// Package mcpserver expose Datalchemist aux assistants IA par le protocole MCP
// (transport Streamable HTTP), sur le même port que l'application : /mcp.
//
// Chaque outil rejoue un appel à l'API REST, en interne et avec le jeton API de
// l'appelant. Les droits sont donc exactement ceux de l'API : authentification,
// portée du jeton (lecture / écriture), administrateur, ACL des vues, et
// réveil du connecteur Git après une écriture.
package mcpserver

import (
	"bytes"
	"context"
	"datalchemist/apidocs"
	"datalchemist/database"
	"datalchemist/utils/token"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/viper"
)

// maxResultBytes borne la réponse renvoyée à l'assistant : les données d'une
// vue peuvent peser plusieurs mégaoctets, bien au-delà de ce qu'un modèle peut
// lire utilement.
const maxResultBytes = 200_000

const instructions = `Datalchemist assemble des données (sources), les met en forme (objets : template Nunjucks + JavaScript) et les affiche dans des vues (grille GridStack).
Les outils agissent avec les droits de l'utilisateur propriétaire du jeton : la lecture du contenu (list_*, get_source, get_item), toute écriture et toute l'administration sont réservées aux administrateurs ; un jeton en lecture seule refuse toute écriture.
Tout ce que l'API REST permet à un jeton est disponible : des outils dédiés pour le contenu, les paramètres (dont le menu), les utilisateurs, groupes, ACL, secrets, connecteurs et archives, et api_request pour toute autre route /api. Seules la gestion des jetons API et le changement de son propre mot de passe restent réservés à une session de l'interface.
Avant de modifier une entité, lisez-la (get_*) ; après avoir écrit une source, vérifiez-la avec get_source_data et debug=true.
Les outils d'administration (utilisateurs, groupes, ACL, secrets, connecteurs, suppressions) ont un effet immédiat sur l'instance : ne les utilisez que sur demande explicite de l'utilisateur.
Ne mettez jamais de secret en clair dans une source : référencez un secret par son nom avec {{ secret.nom | secret }}. N'enregistrez un secret (save_secret) qu'avec une valeur fournie par l'utilisateur, sans jamais l'inventer ni la répéter.
Avant de créer ou modifier du contenu, lisez le guide complet avec l'outil get_guide (aussi disponible en ressource ` + guideURI + `).`

// guideURI identifie la ressource MCP qui sert le guide d'écriture du contenu.
const guideURI = "datalchemist://guide"

// Handler renvoie le point d'entrée MCP. api est le routeur de l'application :
// les outils l'appellent directement, sans repasser par le réseau.
func Handler(api http.Handler) http.Handler {
	server := NewServer(api)
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		// Sans session côté serveur : chaque requête porte son jeton et est
		// authentifiée à nouveau, rien à expirer ni à partager entre instances.
		Stateless:    true,
		JSONResponse: true,
		// La protection contre le DNS rebinding rejette une requête reçue sur
		// 127.0.0.1 avec un Host public, ce qui est le cas derrière un reverse
		// proxy local. Elle protège un serveur sans authentification ; ici
		// chaque requête exige un jeton qu'une page piégée ne peut pas avoir.
		DisableLocalhostProtection: true,
	})
	return auth.RequireBearerToken(verifyApiToken, &auth.RequireBearerTokenOptions{
		AllowMissingExpiration: true,
	})(streamable)
}

// verifyApiToken n'accepte que les jetons API : un JWT de session n'a rien à
// faire hors du navigateur, et le cookie n'est pas lu (pas de CSRF possible).
func verifyApiToken(_ context.Context, raw string, _ *http.Request) (*auth.TokenInfo, error) {
	if !token.IsApiToken(raw) {
		return nil, fmt.Errorf("%w: an api token is required", auth.ErrInvalidToken)
	}
	apiToken, err := database.ApiTokenByHash(token.HashApiToken(raw), time.Now())
	if errors.Is(err, database.ErrApiTokenNotFound) {
		return nil, fmt.Errorf("%w: unknown, revoked or expired token", auth.ErrInvalidToken)
	}
	if err != nil {
		return nil, err
	}
	info := &auth.TokenInfo{
		UserID: strconv.FormatUint(uint64(apiToken.User), 10),
		Scopes: []string{apiToken.Scope},
	}
	if apiToken.ExpiresAt != nil {
		info.Expiration = *apiToken.ExpiresAt
	}
	return info, nil
}

// NewServer construit le serveur MCP et déclare ses outils.
func NewServer(api http.Handler) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "datalchemist",
		Title:   "Datalchemist",
		Version: viper.GetString("version"),
	}, &mcp.ServerOptions{Instructions: instructions})
	registerTools(server, &client{api: api})
	server.AddResource(&mcp.Resource{
		URI:         guideURI,
		Name:        "guide",
		Title:       "Guide d'écriture du contenu Datalchemist",
		Description: "Comment écrire sources, objets et vues : formats, templating, secrets, vérifications.",
		MIMEType:    "text/markdown",
	}, readGuide)
	return server
}

// readGuide sert le guide d'utilisation, le même que GET /api/guide.
func readGuide(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
	return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
		URI:      req.Params.URI,
		MIMEType: "text/markdown",
		Text:     string(apidocs.Guide()),
	}}}, nil
}

// client rejoue des appels à l'API REST avec le jeton de l'appelant MCP.
type client struct {
	api http.Handler
}

// apiError est une réponse en erreur de l'API, rendue lisible pour l'assistant.
type apiError struct {
	status int
	body   string
}

func (e *apiError) Error() string {
	switch e.status {
	case http.StatusUnauthorized:
		return "unauthorized: the api token is invalid or expired"
	case http.StatusForbidden:
		if strings.Contains(e.body, "token_read_only") {
			return "forbidden: this api token is read-only"
		}
		if strings.Contains(e.body, "session_required") {
			return "forbidden: this action is reserved to a session of the web interface, an api token cannot do it"
		}
		return "forbidden: this user is not allowed to do this (administrator rights or view ACL required)"
	}
	return fmt.Sprintf("api error %d: %s", e.status, strings.TrimSpace(e.body))
}

func (c *client) do(ctx context.Context, req *mcp.CallToolRequest, method, path string, query url.Values, body any) ([]byte, error) {
	var reader io.Reader
	contentType := ""
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(encoded)
		contentType = "application/json"
	}
	recorder, err := c.send(ctx, req, method, path, query, contentType, reader)
	if err != nil {
		return nil, err
	}
	return recorder.Body.Bytes(), nil
}

// send rejoue une requête sur le routeur de l'application et renvoie la
// réponse entière : do suffit quand seul le corps JSON compte.
func (c *client) send(ctx context.Context, req *mcp.CallToolRequest, method, path string, query url.Values, contentType string, body io.Reader) (*httptest.ResponseRecorder, error) {
	if len(query) > 0 {
		path += "?" + query.Encode()
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	// Seul le jeton est transmis : ni cookie, ni Accept-Encoding (la réponse
	// doit rester en clair pour être relue ici).
	if req != nil && req.Extra != nil && req.Extra.Header != nil {
		httpReq.Header.Set("Authorization", req.Extra.Header.Get("Authorization"))
	}
	if contentType != "" {
		httpReq.Header.Set("Content-Type", contentType)
	}

	recorder := httptest.NewRecorder()
	c.api.ServeHTTP(recorder, httpReq)
	if recorder.Code >= http.StatusBadRequest {
		return nil, &apiError{status: recorder.Code, body: recorder.Body.String()}
	}
	return recorder, nil
}

// getJSON décode une réponse de l'API dans out.
func (c *client) getJSON(ctx context.Context, req *mcp.CallToolRequest, path string, out any) error {
	raw, err := c.do(ctx, req, http.MethodGet, path, nil, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// textResult renvoie une réponse brute de l'API comme contenu texte, tronquée
// au besoin.
func textResult(raw []byte) *mcp.CallToolResult {
	text := string(raw)
	if len(text) > maxResultBytes {
		text = text[:maxResultBytes] + fmt.Sprintf("\n… [tronqué : %d octets au total, affinez la requête]", len(raw))
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// jsonResult sérialise une valeur comme contenu texte.
func jsonResult(value any) (*mcp.CallToolResult, error) {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	return textResult(raw), nil
}
