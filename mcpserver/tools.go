package mcpserver

import (
	"context"
	"datalchemist/apidocs"
	"datalchemist/models"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ---- Entrées des outils

type noInput struct{}

type refInput struct {
	ID string `json:"id" jsonschema:"identifiant numérique ou nom de l'entité"`
}

type idInput struct {
	ID uint `json:"id" jsonschema:"identifiant numérique de l'entité"`
}

type dataInput struct {
	ID  uint                `json:"id" jsonschema:"identifiant numérique de l'entité"`
	Get map[string][]string `json:"get,omitempty" jsonschema:"paramètres d'URL de la vue, visibles comme get.<nom> (chaque valeur est un tableau)"`
}

type sourceDataInput struct {
	dataInput
	Debug bool `json:"debug,omitempty" jsonschema:"renvoie aussi le statut, la durée et la raison d'échec de chaque source chargée"`
}

type saveSourceInput struct {
	ID       uint   `json:"id,omitempty" jsonschema:"identifiant de la source à modifier ; absent pour en créer une"`
	Name     string `json:"name,omitempty" jsonschema:"nom unique de la source (obligatoire à la création)"`
	Config   any    `json:"config,omitempty" jsonschema:"définition de la source : {src, type, path, query, loop, parameters}"`
	Requires []uint `json:"requires,omitempty" jsonschema:"ID des sources dont celle-ci dépend ; remplace la liste existante"`
}

type saveItemInput struct {
	ID         uint    `json:"id,omitempty" jsonschema:"identifiant de l'objet à modifier ; absent pour en créer un"`
	Name       string  `json:"name,omitempty" jsonschema:"nom unique de l'objet (obligatoire à la création)"`
	Template   *string `json:"template,omitempty" jsonschema:"template HTML + Nunjucks, rendu dans le navigateur avec sn, sid et get"`
	Javascript *string `json:"javascript,omitempty" jsonschema:"JavaScript exécuté après le rendu du template"`
	Sources    []uint  `json:"sources,omitempty" jsonschema:"ID des sources utilisées par l'objet ; remplace la liste existante"`
}

type saveViewInput struct {
	ID        uint   `json:"id,omitempty" jsonschema:"identifiant de la vue à modifier ; absent pour en créer une"`
	Name      string `json:"name,omitempty" jsonschema:"nom unique de la vue (obligatoire à la création)"`
	Layout    any    `json:"layout,omitempty" jsonschema:"mise en page GridStack version 2 : {version: 2, float: false, items: [{x, y, w, h, id, title, itemid, autoResize}]}"`
	Protected *bool  `json:"protected,omitempty" jsonschema:"true réserve la vue aux groupes autorisés par les ACL"`
}

// ---- Déclaration

func registerTools(server *mcp.Server, c *client) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	destructive := true
	notDestructive := false
	write := &mcp.ToolAnnotations{DestructiveHint: &notDestructive}
	remove := &mcp.ToolAnnotations{DestructiveHint: &destructive}

	mcp.AddTool(server, &mcp.Tool{Name: "get_guide", Annotations: readOnly,
		Description: "Guide complet pour écrire sources, objets et vues : formats attendus, templating, secrets, liens, vérifications. " +
			"À lire avant de créer ou modifier du contenu."}, getGuide)

	mcp.AddTool(server, &mcp.Tool{Name: "whoami", Annotations: readOnly,
		Description: "Utilisateur du jeton, s'il est administrateur, et la portée du jeton (read ou write)."}, c.whoami)

	mcp.AddTool(server, &mcp.Tool{Name: "list_sources", Annotations: readOnly,
		Description: "Liste les sources de données (id, nom). Administrateurs."}, c.list("/api/sources"))
	mcp.AddTool(server, &mcp.Tool{Name: "list_items", Annotations: readOnly,
		Description: "Liste les objets (id, nom). Administrateurs."}, c.list("/api/items"))
	mcp.AddTool(server, &mcp.Tool{Name: "list_views", Annotations: readOnly,
		Description: "Liste les vues (id, nom, protection). Administrateurs."}, c.list("/api/views"))

	mcp.AddTool(server, &mcp.Tool{Name: "get_source", Annotations: readOnly,
		Description: "Définition d'une source et ses dépendances. Administrateurs."}, c.getSource)
	mcp.AddTool(server, &mcp.Tool{Name: "get_item", Annotations: readOnly,
		Description: "Template, JavaScript et sources d'un objet. Administrateurs."}, c.getItem)
	mcp.AddTool(server, &mcp.Tool{Name: "get_view", Annotations: readOnly,
		Description: "Nom, protection et mise en page d'une vue. Selon les ACL de la vue."}, c.getView)

	mcp.AddTool(server, &mcp.Tool{Name: "get_source_data", Annotations: readOnly,
		Description: "Charge une source et renvoie sa valeur ; avec debug, le diagnostic de chaque source chargée. Administrateurs."}, c.getSourceData)
	mcp.AddTool(server, &mcp.Tool{Name: "get_item_data", Annotations: readOnly,
		Description: "Données reçues par le template d'un objet (sn, sid, get). Administrateurs."}, c.dataTool("/api/data/item/"))
	mcp.AddTool(server, &mcp.Tool{Name: "get_view_data", Annotations: readOnly,
		Description: "Données de toutes les sources d'une vue. Selon les ACL de la vue."}, c.dataTool("/api/data/view/"))

	mcp.AddTool(server, &mcp.Tool{Name: "save_source", Annotations: write,
		Description: "Crée une source (sans id) ou modifie une source existante : seuls les champs fournis changent. " +
			"config : src (url, file, database, text), type (json, yml, xml, hcl, csv, text ; sqlite, postgres, mysql pour database), " +
			"path (URL, chemin ou chaîne de connexion, templaté en Gonja : {{ sn.autre_source.champ }}, {{ get.param[0] }}, {{ secret.nom | secret }}), " +
			"query (contenu si src=text, requête SQL si src=database), loop (chemin GJSON à itérer, l'élément courant est {{ item }}), " +
			"parameters.url {method, headers [{key, value}], data, authentication {enabled, user, password}, skipverify, proxy}. " +
			"Une source ne voit que les sources listées dans requires. Administrateurs, jeton en écriture."}, c.saveSource)
	mcp.AddTool(server, &mcp.Tool{Name: "save_item", Annotations: write,
		Description: "Crée un objet (sans id) ou modifie un objet existant : seuls les champs fournis changent. " +
			"Le template Nunjucks reçoit sn.<source>, sid.s<id> et get ; filtres en plus des standards : find, fromjson, date, setAttribute, split. " +
			"Bootstrap 5, Bootstrap Icons, DataTables et Mermaid sont déjà chargés. Sans sources, l'objet ne reçoit aucune donnée. " +
			"Administrateurs, jeton en écriture."}, c.saveItem)
	mcp.AddTool(server, &mcp.Tool{Name: "save_view", Annotations: write,
		Description: "Crée une vue (sans id) ou modifie une vue existante : seuls les champs fournis changent. " +
			"Grille de 12 colonnes, h en cellules de 70 px, itemid est l'ID numérique d'un objet, id un identifiant unique de widget (w_0, w_1…). " +
			"Administrateurs, jeton en écriture."}, c.saveView)

	mcp.AddTool(server, &mcp.Tool{Name: "delete_source", Annotations: remove,
		Description: "Supprime une source. Administrateurs, jeton en écriture."}, c.deleteTool("/api/source/"))
	mcp.AddTool(server, &mcp.Tool{Name: "delete_item", Annotations: remove,
		Description: "Supprime un objet. Administrateurs, jeton en écriture."}, c.deleteTool("/api/item/"))
	mcp.AddTool(server, &mcp.Tool{Name: "delete_view", Annotations: remove,
		Description: "Supprime une vue. Administrateurs, jeton en écriture."}, c.deleteTool("/api/view/"))

	registerAdminTools(server, c)
}

// ---- Lecture

func getGuide(context.Context, *mcp.CallToolRequest, noInput) (*mcp.CallToolResult, any, error) {
	return textResult(apidocs.Guide()), nil, nil
}

func (c *client) whoami(ctx context.Context, req *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	var user models.Users
	if err := c.getJSON(ctx, req, "/api/user", &user); err != nil {
		return nil, nil, err
	}
	var admin struct {
		Admin bool `json:"admin"`
	}
	if err := c.getJSON(ctx, req, "/api/auth/isadmin", &admin); err != nil {
		return nil, nil, err
	}
	scope := ""
	if req != nil && req.Extra != nil && req.Extra.TokenInfo != nil && len(req.Extra.TokenInfo.Scopes) > 0 {
		scope = req.Extra.TokenInfo.Scopes[0]
	}
	result, err := jsonResult(map[string]any{"id": user.ID, "name": user.Name, "admin": admin.Admin, "token_scope": scope})
	return result, nil, err
}

func (c *client) list(path string) mcp.ToolHandlerFor[noInput, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
		raw, err := c.do(ctx, req, http.MethodGet, path, nil, nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(raw), nil, nil
	}
}

func (c *client) getSource(ctx context.Context, req *mcp.CallToolRequest, in refInput) (*mcp.CallToolResult, any, error) {
	source, err := c.source(ctx, req, in.ID)
	if err != nil {
		return nil, nil, err
	}
	requires, err := c.links(ctx, req, "/api/source/sources/", source.ID)
	if err != nil {
		return nil, nil, err
	}
	result, err := jsonResult(map[string]any{
		"id":         source.ID,
		"name":       source.Name,
		"parameters": source.Parameters,
		"config":     decodeFlexible(source.JSON),
		"requires":   requires,
	})
	return result, nil, err
}

func (c *client) getItem(ctx context.Context, req *mcp.CallToolRequest, in refInput) (*mcp.CallToolResult, any, error) {
	item, err := c.item(ctx, req, in.ID)
	if err != nil {
		return nil, nil, err
	}
	sources, err := c.links(ctx, req, "/api/item/sources/", item.ID)
	if err != nil {
		return nil, nil, err
	}
	result, err := jsonResult(map[string]any{
		"id":         item.ID,
		"name":       item.Name,
		"parameters": decodeFlexible(item.Parameters),
		"template":   item.Template,
		"javascript": item.Javascript,
		"sources":    sources,
	})
	return result, nil, err
}

func (c *client) getView(ctx context.Context, req *mcp.CallToolRequest, in refInput) (*mcp.CallToolResult, any, error) {
	view, err := c.view(ctx, req, in.ID)
	if err != nil {
		return nil, nil, err
	}
	result, err := jsonResult(map[string]any{
		"id":        view.ID,
		"name":      view.Name,
		"protected": view.Protected,
		"layout":    decodeFlexible(view.Parameters),
	})
	return result, nil, err
}

func (c *client) getSourceData(ctx context.Context, req *mcp.CallToolRequest, in sourceDataInput) (*mcp.CallToolResult, any, error) {
	path := "/api/data/source/" + strconv.FormatUint(uint64(in.ID), 10)
	if in.Debug {
		path += "/debug"
	}
	raw, err := c.do(ctx, req, http.MethodGet, path, url.Values(in.Get), nil)
	if err != nil {
		return nil, nil, err
	}
	return textResult(raw), nil, nil
}

func (c *client) dataTool(prefix string) mcp.ToolHandlerFor[dataInput, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in dataInput) (*mcp.CallToolResult, any, error) {
		raw, err := c.do(ctx, req, http.MethodGet, prefix+strconv.FormatUint(uint64(in.ID), 10), url.Values(in.Get), nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(raw), nil, nil
	}
}

// ---- Écriture

func (c *client) saveSource(ctx context.Context, req *mcp.CallToolRequest, in saveSourceInput) (*mcp.CallToolResult, any, error) {
	source := models.Sources{}
	if in.ID != 0 {
		existing, err := c.source(ctx, req, strconv.FormatUint(uint64(in.ID), 10))
		if err != nil {
			return nil, nil, err
		}
		source = existing
	} else if in.Name == "" {
		return nil, nil, errors.New("name is required to create a source")
	}
	if in.Name != "" {
		source.Name = in.Name
	}
	if in.Config != nil {
		encoded, err := encodeFlexible(in.Config)
		if err != nil {
			return nil, nil, fmt.Errorf("config: %w", err)
		}
		source.JSON = encoded
	}

	id, err := c.save(ctx, req, "/api/source", source)
	if err != nil {
		return nil, nil, err
	}
	if in.Requires != nil {
		if err := c.syncLinks(ctx, req, id, in.Requires, "/api/source/sources/", "/api/source/require", "/api/source/",
			func(id, target uint) any { return models.Source_require{Source: id, Require: target} }); err != nil {
			return nil, nil, err
		}
	}
	result, err := jsonResult(map[string]any{"id": id, "name": source.Name})
	return result, nil, err
}

func (c *client) saveItem(ctx context.Context, req *mcp.CallToolRequest, in saveItemInput) (*mcp.CallToolResult, any, error) {
	item := models.Items{}
	if in.ID != 0 {
		existing, err := c.item(ctx, req, strconv.FormatUint(uint64(in.ID), 10))
		if err != nil {
			return nil, nil, err
		}
		item = existing
	} else if in.Name == "" {
		return nil, nil, errors.New("name is required to create an item")
	}
	if in.Name != "" {
		item.Name = in.Name
	}
	if in.Template != nil {
		item.Template = *in.Template
	}
	if in.Javascript != nil {
		item.Javascript = *in.Javascript
	}

	id, err := c.save(ctx, req, "/api/item", item)
	if err != nil {
		return nil, nil, err
	}
	if in.Sources != nil {
		if err := c.syncLinks(ctx, req, id, in.Sources, "/api/item/sources/", "/api/item/require", "/api/item/",
			func(id, target uint) any { return models.Item_sources{Item: id, Source: target} }); err != nil {
			return nil, nil, err
		}
	}
	result, err := jsonResult(map[string]any{"id": id, "name": item.Name})
	return result, nil, err
}

func (c *client) saveView(ctx context.Context, req *mcp.CallToolRequest, in saveViewInput) (*mcp.CallToolResult, any, error) {
	view := models.Views{}
	if in.ID != 0 {
		existing, err := c.view(ctx, req, strconv.FormatUint(uint64(in.ID), 10))
		if err != nil {
			return nil, nil, err
		}
		view = existing
	} else if in.Name == "" {
		return nil, nil, errors.New("name is required to create a view")
	}
	if in.Name != "" {
		view.Name = in.Name
	}
	if in.Layout != nil {
		encoded, err := encodeFlexible(in.Layout)
		if err != nil {
			return nil, nil, fmt.Errorf("layout: %w", err)
		}
		view.Parameters = encoded
	}
	if in.Protected != nil {
		view.Protected = *in.Protected
	}

	id, err := c.save(ctx, req, "/api/view", view)
	if err != nil {
		return nil, nil, err
	}
	result, err := jsonResult(map[string]any{"id": id, "name": view.Name})
	return result, nil, err
}

func (c *client) deleteTool(prefix string) mcp.ToolHandlerFor[idInput, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in idInput) (*mcp.CallToolResult, any, error) {
		raw, err := c.do(ctx, req, http.MethodDelete, prefix+strconv.FormatUint(uint64(in.ID), 10), nil, nil)
		if err != nil {
			return nil, nil, err
		}
		if string(raw) == "0" {
			return nil, nil, fmt.Errorf("nothing deleted: id %d not found", in.ID)
		}
		result, err := jsonResult(map[string]any{"deleted": in.ID})
		return result, nil, err
	}
}

// ---- Accès à l'API

func (c *client) source(ctx context.Context, req *mcp.CallToolRequest, ref string) (models.Sources, error) {
	var source models.Sources
	err := c.getJSON(ctx, req, "/api/source/"+url.PathEscape(ref), &source)
	if err == nil && source.ID == 0 {
		err = fmt.Errorf("source %q not found", ref)
	}
	return source, err
}

func (c *client) item(ctx context.Context, req *mcp.CallToolRequest, ref string) (models.Items, error) {
	var item models.Items
	err := c.getJSON(ctx, req, "/api/item/"+url.PathEscape(ref), &item)
	if err == nil && item.ID == 0 {
		err = fmt.Errorf("item %q not found", ref)
	}
	return item, err
}

func (c *client) view(ctx context.Context, req *mcp.CallToolRequest, ref string) (models.Views, error) {
	var view models.Views
	err := c.getJSON(ctx, req, "/api/view/"+url.PathEscape(ref), &view)
	if err == nil && view.ID == 0 {
		err = fmt.Errorf("view %q not found", ref)
	}
	return view, err
}

// save écrit une entité et renvoie son identifiant. L'API répond 0 quand
// l'écriture échoue sans erreur explicite (nom déjà pris notamment).
func (c *client) save(ctx context.Context, req *mcp.CallToolRequest, path string, entity any) (uint, error) {
	raw, err := c.do(ctx, req, http.MethodPost, path, nil, entity)
	if err != nil {
		return 0, err
	}
	var id uint
	if err := json.Unmarshal(raw, &id); err != nil {
		return 0, fmt.Errorf("unexpected api response: %s", raw)
	}
	if id == 0 {
		return 0, errors.New("save failed: the name is probably already used")
	}
	return id, nil
}

type link struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

func (c *client) links(ctx context.Context, req *mcp.CallToolRequest, prefix string, id uint) ([]link, error) {
	var entities []link
	if err := c.getJSON(ctx, req, prefix+strconv.FormatUint(uint64(id), 10), &entities); err != nil {
		return nil, err
	}
	if entities == nil {
		entities = []link{}
	}
	return entities, nil
}

// syncLinks remplace les liens d'une entité vers des sources par wanted.
func (c *client) syncLinks(ctx context.Context, req *mcp.CallToolRequest, id uint, wanted []uint,
	listPrefix, addPath, deletePrefix string, newLink func(id, target uint) any) error {
	current, err := c.links(ctx, req, listPrefix, id)
	if err != nil {
		return err
	}
	existing := map[uint]bool{}
	for _, l := range current {
		existing[l.ID] = true
	}
	keep := map[uint]bool{}
	for _, target := range wanted {
		keep[target] = true
		if !existing[target] {
			if _, err := c.do(ctx, req, http.MethodPost, addPath, nil, newLink(id, target)); err != nil {
				return err
			}
		}
	}
	for target := range existing {
		if !keep[target] {
			path := fmt.Sprintf("%s%d/require/%d", deletePrefix, id, target)
			if _, err := c.do(ctx, req, http.MethodDelete, path, nil, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// decodeFlexible présente un champ texte JSON comme un objet quand il en est
// un, pour que l'assistant le lise sans double échappement.
func decodeFlexible(text string) any {
	var value any
	if text != "" && json.Unmarshal([]byte(text), &value) == nil {
		switch value.(type) {
		case map[string]any, []any:
			return value
		}
	}
	return text
}

// encodeFlexible est l'inverse : un objet est stocké en JSON, une chaîne telle
// quelle.
func encodeFlexible(value any) (string, error) {
	if text, ok := value.(string); ok {
		return text, nil
	}
	encoded, err := json.Marshal(value)
	return string(encoded), err
}
