package mcpserver

import (
	"bytes"
	"context"
	"datalchemist/models"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Outils d'administration : tout ce que l'API offre à un jeton en dehors du
// contenu (paramètres, comptes, droits, secrets, connecteurs, archives), et
// api_request pour les routes qui n'ont pas d'outil dédié. Comme les autres,
// ils rejouent l'API : aucun droit n'est accordé ici.

// ---- Entrées des outils

type apiRequestInput struct {
	Method string              `json:"method" jsonschema:"GET, POST, PUT ou DELETE"`
	Path   string              `json:"path" jsonschema:"route de l'API, commençant par /api/ (ex. /api/view/12/duplicate)"`
	Query  map[string][]string `json:"query,omitempty" jsonschema:"paramètres de la query string (chaque valeur est un tableau)"`
	Body   any                 `json:"body,omitempty" jsonschema:"corps JSON de la requête"`
}

type saveParameterInput struct {
	Name  string `json:"name" jsonschema:"nom du paramètre (menu, name, defaultview, lang, bg_color_light, ldap_…) ; voir get_parameters"`
	Value string `json:"value" jsonschema:"nouvelle valeur, toujours une chaîne ; pour menu, le YAML complet du menu"`
}

type saveUserInput struct {
	ID       uint   `json:"id,omitempty" jsonschema:"identifiant de l'utilisateur à modifier ; absent pour en créer un"`
	Name     string `json:"name,omitempty" jsonschema:"nom de connexion, unique (obligatoire à la création)"`
	Type     string `json:"type,omitempty" jsonschema:"type de compte : local (par défaut à la création), ldap ou gitlab"`
	Password string `json:"password,omitempty" jsonschema:"mot de passe d'un compte local, fourni par l'utilisateur ; obligatoire à la création d'un compte local, réinitialise le mot de passe en modification"`
	Lang     string `json:"lang,omitempty" jsonschema:"langue de l'interface (fr, en, default)"`
	Theme    string `json:"theme,omitempty" jsonschema:"thème de l'interface (light, dark, default)"`
}

type saveGroupInput struct {
	ID          uint    `json:"id,omitempty" jsonschema:"identifiant du groupe à modifier ; absent pour en créer un"`
	Name        string  `json:"name,omitempty" jsonschema:"nom unique du groupe (obligatoire à la création)"`
	Description *string `json:"description,omitempty" jsonschema:"description du groupe"`
}

type membershipInput struct {
	User   uint `json:"user" jsonschema:"identifiant de l'utilisateur"`
	Group  uint `json:"group" jsonschema:"identifiant du groupe (1 = administrateurs)"`
	Member bool `json:"member" jsonschema:"true ajoute l'utilisateur au groupe, false l'en retire"`
}

type viewAccessInput struct {
	View    uint `json:"view" jsonschema:"identifiant de la vue"`
	Group   uint `json:"group" jsonschema:"identifiant du groupe"`
	Allowed bool `json:"allowed" jsonschema:"true autorise le groupe à voir la vue, false retire l'autorisation"`
}

type groupLinksInput struct {
	Group     uint   `json:"group,omitempty" jsonschema:"identifiant du groupe local ; absent pour tous les liens"`
	Connector string `json:"connector,omitempty" jsonschema:"connecteur des liens : gitlab (par défaut) ou ldap"`
}

type addGroupLinkInput struct {
	Group        uint   `json:"group" jsonschema:"identifiant du groupe local"`
	ExternalID   string `json:"external_id,omitempty" jsonschema:"identifiant numérique du groupe GitLab ; inutilisé pour ldap"`
	ExternalPath string `json:"external_path,omitempty" jsonschema:"chemin complet du groupe GitLab (l'un des deux suffit), ou DN du groupe LDAP"`
	Connector    string `json:"connector,omitempty" jsonschema:"connecteur du lien : gitlab (par défaut) ou ldap"`
}

type deleteGroupLinkInput struct {
	Group     uint   `json:"group" jsonschema:"identifiant du groupe local"`
	Link      uint   `json:"link" jsonschema:"identifiant du lien, donné par list_group_links"`
	Connector string `json:"connector,omitempty" jsonschema:"connecteur des liens : gitlab (par défaut) ou ldap"`
}

type saveSecretInput struct {
	ID     uint   `json:"id,omitempty" jsonschema:"identifiant du secret à modifier ; absent pour en créer un"`
	Name   string `json:"name,omitempty" jsonschema:"nom unique du secret, celui de {{ secret.nom | secret }} (obligatoire à la création)"`
	Secret string `json:"secret" jsonschema:"valeur en clair, fournie par l'utilisateur ; chiffrée par le serveur et jamais relue"`
}

type connectorInput struct {
	Action      string `json:"action" jsonschema:"get, save, test, enable ou disable ; pour git aussi status et sync"`
	Config      any    `json:"config,omitempty" jsonschema:"configuration publique (save, test) ; remplace la configuration entière, la lire d'abord avec get"`
	Credentials any    `json:"credentials,omitempty" jsonschema:"identifiants à modifier (save, test) : un champ absent est inchangé, vide il est effacé"`
	Direction   string `json:"direction,omitempty" jsonschema:"git, action enable : local ou remote, le côté qui fait foi au premier cycle"`
}

type gitConflictInput struct {
	Kind string `json:"kind" jsonschema:"type d'entité : source, item, view ou secret"`
	ID   uint   `json:"id" jsonschema:"identifiant de l'entité en conflit"`
	Keep string `json:"keep,omitempty" jsonschema:"absent : renvoie les deux versions ; local ou remote : tranche le conflit"`
}

type exportBundleInput struct {
	Selection  any    `json:"selection" jsonschema:"entités à exporter, par nom : {sources: [], items: [], views: [], secrets: []}"`
	Passphrase string `json:"passphrase,omitempty" jsonschema:"phrase de passe qui chiffre les secrets exportés, fournie par l'utilisateur ; obligatoire si la sélection en contient"`
}

type importBundleInput struct {
	Archive    string `json:"archive_base64" jsonschema:"archive zip encodée en base64, telle que renvoyée par export_bundle"`
	Decisions  any    `json:"decisions,omitempty" jsonschema:"absent : aperçu sans rien écrire ; sinon applique l'archive : [{type, name, action: create|update|skip, as}]"`
	Passphrase string `json:"passphrase,omitempty" jsonschema:"phrase de passe de l'archive, si elle contient des secrets"`
}

// ---- Déclaration

func registerAdminTools(server *mcp.Server, c *client) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	destructive := true
	notDestructive := false
	write := &mcp.ToolAnnotations{DestructiveHint: &notDestructive}
	remove := &mcp.ToolAnnotations{DestructiveHint: &destructive}

	mcp.AddTool(server, &mcp.Tool{Name: "api_request", Annotations: remove,
		Description: "Rejoue n'importe quelle route de l'API REST (/api/…) avec les droits du jeton, pour ce qu'aucun outil dédié ne couvre : " +
			"duplication (POST /api/source|item|view/:id/duplicate), test LDAP (POST /api/connector/ldap/test), résolution d'un export (POST /api/export/resolve)… " +
			"La spécification se lit par GET /api/openapi.yaml. Préférer un outil dédié quand il existe. " +
			"Les routes de gestion des jetons API et du mot de passe restent refusées à un jeton."}, c.apiRequest)

	mcp.AddTool(server, &mcp.Tool{Name: "get_parameters", Annotations: readOnly,
		Description: "Paramètres de l'application : nom, menu (YAML), vue par défaut, langue, couleurs, annuaire ldap_*. Administrateurs."},
		c.list("/api/parameters/admin"))
	mcp.AddTool(server, &mcp.Tool{Name: "save_parameter", Annotations: write,
		Description: "Modifie un paramètre de l'application. Lire d'abord get_parameters : la valeur est remplacée en entier. " +
			"menu est une liste YAML d'entrées {name, link, icon, newtab, external}, {divider: true} ou {name, icon, subitems: [...]} ; " +
			"link vaut /view/<id> pour une vue, icon est une classe Bootstrap Icons (bi bi-diagram-3). " +
			"defaultview est l'ID de la vue d'accueil. Administrateurs, jeton en écriture."}, c.saveParameter)

	mcp.AddTool(server, &mcp.Tool{Name: "list_users", Annotations: readOnly,
		Description: "Liste les utilisateurs (id, nom, type, langue, thème), sans mot de passe. Administrateurs."}, c.list("/api/users"))
	mcp.AddTool(server, &mcp.Tool{Name: "save_user", Annotations: write,
		Description: "Crée un utilisateur (sans id) ou modifie un utilisateur existant : seuls les champs fournis changent. " +
			"Un mot de passe fourni en modification réinitialise celui du compte. Ne jamais inventer un mot de passe : le demander. " +
			"Les droits se donnent ensuite avec set_membership. Administrateurs, jeton en écriture."}, c.saveUser)
	mcp.AddTool(server, &mcp.Tool{Name: "delete_user", Annotations: remove,
		Description: "Supprime un utilisateur, ses appartenances et ses jetons API. Administrateurs, jeton en écriture."}, c.deleteTool("/api/user/"))

	mcp.AddTool(server, &mcp.Tool{Name: "list_groups", Annotations: readOnly,
		Description: "Liste les groupes (id, nom, description). Le groupe 1 est celui des administrateurs. Administrateurs."}, c.list("/api/groups"))
	mcp.AddTool(server, &mcp.Tool{Name: "save_group", Annotations: write,
		Description: "Crée un groupe (sans id) ou modifie un groupe existant : seuls les champs fournis changent. Administrateurs, jeton en écriture."}, c.saveGroup)
	mcp.AddTool(server, &mcp.Tool{Name: "delete_group", Annotations: remove,
		Description: "Supprime un groupe, ses appartenances, ses ACL et ses liens externes. Administrateurs, jeton en écriture."}, c.deleteTool("/api/group/"))

	mcp.AddTool(server, &mcp.Tool{Name: "list_memberships", Annotations: readOnly,
		Description: "Groupes de chaque utilisateur : {id utilisateur: [id de groupes]}. Administrateurs."}, c.list("/api/roles/users"))
	mcp.AddTool(server, &mcp.Tool{Name: "set_membership", Annotations: remove,
		Description: "Ajoute un utilisateur à un groupe ou l'en retire. Ajouter au groupe 1 rend administrateur ; " +
			"en retirer le dernier administrateur rendrait l'instance inadministrable. Administrateurs, jeton en écriture."}, c.setMembership)

	mcp.AddTool(server, &mcp.Tool{Name: "list_acl", Annotations: readOnly,
		Description: "Groupes autorisés par vue : {views: {id de vue: {allow_gid: [id de groupes]}}}. Administrateurs."}, c.list("/api/acl"))
	mcp.AddTool(server, &mcp.Tool{Name: "set_view_access", Annotations: write,
		Description: "Autorise un groupe à voir une vue, ou retire l'autorisation. Les ACL ne comptent que pour une vue protégée " +
			"(save_view avec protected: true) ; les administrateurs voient tout. Administrateurs, jeton en écriture."}, c.setViewAccess)

	mcp.AddTool(server, &mcp.Tool{Name: "list_group_links", Annotations: readOnly,
		Description: "Liens entre groupes locaux et groupes externes (GitLab par défaut, ou LDAP avec connector: ldap), pour un groupe ou pour tous. Administrateurs."}, c.listGroupLinks)
	mcp.AddTool(server, &mcp.Tool{Name: "add_group_link", Annotations: write,
		Description: "Lie un groupe local à un groupe GitLab (identifiant numérique ou chemin complet) ou, avec connector: ldap, à un groupe LDAP (son DN dans external_path) : " +
			"ses membres rejoignent le groupe local à leur connexion. " +
			"Administrateurs, jeton en écriture."}, c.addGroupLink)
	mcp.AddTool(server, &mcp.Tool{Name: "delete_group_link", Annotations: remove,
		Description: "Retire un lien vers un groupe externe (connector: ldap pour un lien LDAP). Administrateurs, jeton en écriture."}, c.deleteGroupLink)

	mcp.AddTool(server, &mcp.Tool{Name: "list_secrets", Annotations: readOnly,
		Description: "Liste les secrets (id, nom), jamais leur valeur. Administrateurs."}, c.list("/api/secrets"))
	mcp.AddTool(server, &mcp.Tool{Name: "save_secret", Annotations: write,
		Description: "Crée un secret (sans id) ou remplace la valeur d'un secret existant. La valeur vient de l'utilisateur : ne jamais l'inventer, ni la répéter dans une réponse. " +
			"Le serveur la chiffre avec la clé de l'instance, qui doit être configurée. Une source l'utilise par {{ secret.nom | secret }}. " +
			"Administrateurs, jeton en écriture."}, c.saveSecret)
	mcp.AddTool(server, &mcp.Tool{Name: "delete_secret", Annotations: remove,
		Description: "Supprime un secret : les sources qui le référencent échoueront. Administrateurs, jeton en écriture."}, c.deleteTool("/api/secret/"))

	mcp.AddTool(server, &mcp.Tool{Name: "git_connector", Annotations: remove,
		Description: "Connecteur Git (miroir du contenu dans un dépôt). action : get (configuration et état), status, " +
			"save et test (config + credentials), enable (direction local ou remote), disable, sync (cycle immédiat). " +
			"Les identifiants enregistrés ne sont jamais relus. Administrateurs ; jeton en écriture sauf get et status."}, c.gitConnector)
	mcp.AddTool(server, &mcp.Tool{Name: "git_conflict", Annotations: remove,
		Description: "Conflit de synchronisation Git d'une entité : sans keep, renvoie les deux versions ; avec keep (local ou remote), garde ce côté et écrase l'autre. " +
			"Administrateurs, jeton en écriture pour trancher."}, c.gitConflict)
	mcp.AddTool(server, &mcp.Tool{Name: "gitlab_connector", Annotations: remove,
		Description: "Connecteur GitLab (authentification OpenID Connect). action : get, save et test (config + credentials), enable, disable. " +
			"Le désactiver ferme la connexion par GitLab. Administrateurs ; jeton en écriture sauf get."}, c.gitlabConnector)

	mcp.AddTool(server, &mcp.Tool{Name: "export_bundle", Annotations: write,
		Description: "Exporte des sources, objets, vues et secrets, choisis par nom, dans une archive zip renvoyée en base64. " +
			"L'archive contient exactement la sélection : POST /api/export/resolve (api_request) calcule les dépendances à y ajouter. " +
			"Administrateurs, jeton en écriture."}, c.exportBundle)
	mcp.AddTool(server, &mcp.Tool{Name: "import_bundle", Annotations: remove,
		Description: "Importe une archive d'export. Sans decisions : aperçu, rien n'est écrit, chaque entité vient avec l'action proposée. " +
			"Avec decisions : écrit l'archive (create, update qui écrase l'entité de même nom, skip). Toujours commencer par l'aperçu. " +
			"Administrateurs, jeton en écriture."}, c.importBundle)
}

// ---- Requête libre

func (c *client) apiRequest(ctx context.Context, req *mcp.CallToolRequest, in apiRequestInput) (*mcp.CallToolResult, any, error) {
	method := strings.ToUpper(strings.TrimSpace(in.Method))
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete:
	default:
		return nil, nil, errors.New("method must be GET, POST, PUT or DELETE")
	}
	// Seules les routes de l'API sont rejouées : ni /mcp, ni une autre origine.
	target, err := url.Parse(in.Path)
	if err != nil || target.Scheme != "" || target.Host != "" ||
		!strings.HasPrefix(target.Path, "/api/") || strings.Contains(target.Path, "..") {
		return nil, nil, errors.New("path must be an api route starting with /api/")
	}
	query := target.Query()
	for name, values := range in.Query {
		for _, value := range values {
			query.Add(name, value)
		}
	}

	var body io.Reader
	contentType := ""
	if in.Body != nil {
		encoded, err := encodeFlexible(in.Body)
		if err != nil {
			return nil, nil, fmt.Errorf("body: %w", err)
		}
		body = strings.NewReader(encoded)
		contentType = "application/json"
	}

	recorder, err := c.send(ctx, req, method, target.EscapedPath(), query, contentType, body)
	if err != nil {
		return nil, nil, err
	}
	raw := recorder.Body.Bytes()
	if !utf8.Valid(raw) {
		return nil, nil, errors.New("the response is binary: use export_bundle to export an archive")
	}
	return okResult(raw), nil, nil
}

// ---- Paramètres

func (c *client) saveParameter(ctx context.Context, req *mcp.CallToolRequest, in saveParameterInput) (*mcp.CallToolResult, any, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, nil, errors.New("name is required")
	}
	// Les paramètres secret_* portent l'empreinte de la clé de l'instance : ils
	// ne sont pas lisibles et les écraser rendrait les secrets indéchiffrables.
	if strings.HasPrefix(name, "secret_") {
		return nil, nil, errors.New("secret_* parameters are managed by the server")
	}
	if _, err := c.do(ctx, req, http.MethodPut, "/api/parameter/"+url.PathEscape(name), nil,
		models.Parameters{Name: name, Value: in.Value}); err != nil {
		return nil, nil, err
	}
	result, err := jsonResult(map[string]any{"name": name, "saved": true})
	return result, nil, err
}

// ---- Utilisateurs et groupes

func (c *client) saveUser(ctx context.Context, req *mcp.CallToolRequest, in saveUserInput) (*mcp.CallToolResult, any, error) {
	user := models.Users{Name: in.Name, Type: in.Type, Password: in.Password, Lang: in.Lang, Theme: in.Theme}

	if in.ID != 0 {
		if err := c.mustExist(ctx, req, "/api/users", "user", in.ID); err != nil {
			return nil, nil, err
		}
		// L'API ignore les champs vides : seuls ceux fournis changent.
		if _, err := c.do(ctx, req, http.MethodPut, "/api/user/"+uintPath(in.ID), nil, user); err != nil {
			return nil, nil, err
		}
		result, err := jsonResult(map[string]any{"id": in.ID})
		return result, nil, err
	}

	if in.Name == "" {
		return nil, nil, errors.New("name is required to create a user")
	}
	if user.Type == "" {
		user.Type = "local"
	}
	if user.Type == "local" && in.Password == "" {
		return nil, nil, errors.New("password is required to create a local user: ask the user for it")
	}
	var created struct {
		ID uint `json:"id"`
	}
	if err := c.sendJSON(ctx, req, http.MethodPost, "/api/user", user, &created); err != nil {
		return nil, nil, err
	}
	if created.ID == 0 {
		return nil, nil, errors.New("save failed: the name is probably already used")
	}
	result, err := jsonResult(map[string]any{"id": created.ID, "name": user.Name, "type": user.Type})
	return result, nil, err
}

func (c *client) saveGroup(ctx context.Context, req *mcp.CallToolRequest, in saveGroupInput) (*mcp.CallToolResult, any, error) {
	group := models.Groups{}
	if in.ID != 0 {
		// L'API remplace le groupe entier : repartir de l'existant.
		groups := map[uint]models.Groups{}
		if err := c.getJSON(ctx, req, "/api/groups", &groups); err != nil {
			return nil, nil, err
		}
		existing, ok := groups[in.ID]
		if !ok {
			return nil, nil, fmt.Errorf("group %d not found", in.ID)
		}
		group = existing
	} else if in.Name == "" {
		return nil, nil, errors.New("name is required to create a group")
	}
	if in.Name != "" {
		group.Name = in.Name
	}
	if in.Description != nil {
		group.Description = *in.Description
	}

	if in.ID != 0 {
		if _, err := c.do(ctx, req, http.MethodPut, "/api/group/"+uintPath(in.ID), nil, group); err != nil {
			return nil, nil, err
		}
		result, err := jsonResult(map[string]any{"id": group.ID, "name": group.Name})
		return result, nil, err
	}
	var created struct {
		ID uint `json:"id"`
	}
	if err := c.sendJSON(ctx, req, http.MethodPost, "/api/group", group, &created); err != nil {
		return nil, nil, err
	}
	if created.ID == 0 {
		return nil, nil, errors.New("save failed: the name is probably already used")
	}
	result, err := jsonResult(map[string]any{"id": created.ID, "name": group.Name})
	return result, nil, err
}

func (c *client) setMembership(ctx context.Context, req *mcp.CallToolRequest, in membershipInput) (*mcp.CallToolResult, any, error) {
	if err := c.mustExist(ctx, req, "/api/users", "user", in.User); err != nil {
		return nil, nil, err
	}
	if err := c.mustExist(ctx, req, "/api/groups", "group", in.Group); err != nil {
		return nil, nil, err
	}
	memberships := map[uint][]uint{}
	if err := c.getJSON(ctx, req, "/api/roles/users", &memberships); err != nil {
		return nil, nil, err
	}
	member := contains(memberships[in.User], in.Group)

	// L'API n'interdit pas les doublons : ne rien écrire si l'état est déjà le bon.
	switch {
	case in.Member && !member:
		if _, err := c.do(ctx, req, http.MethodPost, "/api/roles", nil, map[string]uint{"group": in.Group, "user": in.User}); err != nil {
			return nil, nil, err
		}
	case !in.Member && member:
		path := fmt.Sprintf("/api/roles/user/%d/group/%d", in.User, in.Group)
		if _, err := c.do(ctx, req, http.MethodDelete, path, nil, nil); err != nil {
			return nil, nil, err
		}
	}
	result, err := jsonResult(map[string]any{"user": in.User, "group": in.Group, "member": in.Member, "changed": member != in.Member})
	return result, nil, err
}

// ---- ACL des vues

func (c *client) setViewAccess(ctx context.Context, req *mcp.CallToolRequest, in viewAccessInput) (*mcp.CallToolResult, any, error) {
	if _, err := c.view(ctx, req, uintPath(in.View)); err != nil {
		return nil, nil, err
	}
	if err := c.mustExist(ctx, req, "/api/groups", "group", in.Group); err != nil {
		return nil, nil, err
	}
	var acl struct {
		Views map[string]struct {
			Allowed []uint `json:"allow_gid"`
		} `json:"views"`
	}
	if err := c.getJSON(ctx, req, "/api/acl", &acl); err != nil {
		return nil, nil, err
	}
	allowed := contains(acl.Views[uintPath(in.View)].Allowed, in.Group)

	switch {
	case in.Allowed && !allowed:
		if _, err := c.do(ctx, req, http.MethodPost, "/api/acl", nil, map[string]uint{"view": in.View, "gid": in.Group}); err != nil {
			return nil, nil, err
		}
	case !in.Allowed && allowed:
		path := fmt.Sprintf("/api/acl/view/%d/group/%d", in.View, in.Group)
		if _, err := c.do(ctx, req, http.MethodDelete, path, nil, nil); err != nil {
			return nil, nil, err
		}
	}
	result, err := jsonResult(map[string]any{"view": in.View, "group": in.Group, "allowed": in.Allowed, "changed": allowed != in.Allowed})
	return result, nil, err
}

// ---- Liens vers les groupes externes

func (c *client) listGroupLinks(ctx context.Context, req *mcp.CallToolRequest, in groupLinksInput) (*mcp.CallToolResult, any, error) {
	path := "/api/group/links"
	if in.Group != 0 {
		path = "/api/group/" + uintPath(in.Group) + "/links"
	}
	raw, err := c.do(ctx, req, http.MethodGet, path, connectorQuery(in.Connector), nil)
	if err != nil {
		return nil, nil, err
	}
	return okResult(raw), nil, nil
}

// connectorQuery désigne le connecteur des liens ; absent, l'API retient GitLab.
func connectorQuery(connector string) url.Values {
	if connector == "" {
		return nil
	}
	return url.Values{"connector": {connector}}
}

func (c *client) addGroupLink(ctx context.Context, req *mcp.CallToolRequest, in addGroupLinkInput) (*mcp.CallToolResult, any, error) {
	raw, err := c.do(ctx, req, http.MethodPost, "/api/group/"+uintPath(in.Group)+"/links", connectorQuery(in.Connector),
		map[string]string{"external_id": in.ExternalID, "external_path": in.ExternalPath})
	if err != nil {
		return nil, nil, err
	}
	return okResult(raw), nil, nil
}

func (c *client) deleteGroupLink(ctx context.Context, req *mcp.CallToolRequest, in deleteGroupLinkInput) (*mcp.CallToolResult, any, error) {
	path := fmt.Sprintf("/api/group/%d/links/%d", in.Group, in.Link)
	if _, err := c.do(ctx, req, http.MethodDelete, path, connectorQuery(in.Connector), nil); err != nil {
		return nil, nil, err
	}
	result, err := jsonResult(map[string]any{"deleted": in.Link})
	return result, nil, err
}

// ---- Secrets

func (c *client) saveSecret(ctx context.Context, req *mcp.CallToolRequest, in saveSecretInput) (*mcp.CallToolResult, any, error) {
	// L'API chiffre toujours la valeur reçue : une valeur vide écraserait le
	// secret par une chaîne vide.
	if in.Secret == "" {
		return nil, nil, errors.New("secret is required: ask the user for the value")
	}
	payload := map[string]string{"secret": in.Secret}
	if in.Name != "" {
		payload["name"] = in.Name
	}

	if in.ID != 0 {
		if _, err := c.secretByID(ctx, req, in.ID); err != nil {
			return nil, nil, err
		}
		if _, err := c.do(ctx, req, http.MethodPut, "/api/secret/"+uintPath(in.ID), nil, payload); err != nil {
			return nil, nil, secretError(err)
		}
		result, err := jsonResult(map[string]any{"id": in.ID})
		return result, nil, err
	}

	if in.Name == "" {
		return nil, nil, errors.New("name is required to create a secret")
	}
	if _, err := c.do(ctx, req, http.MethodPost, "/api/secret", nil, payload); err != nil {
		return nil, nil, secretError(err)
	}
	// L'API ne renvoie pas l'identifiant créé : le retrouver par le nom.
	secrets, err := c.secrets(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	for _, secret := range secrets {
		if secret.Name == in.Name {
			result, err := jsonResult(map[string]any{"id": secret.ID, "name": secret.Name})
			return result, nil, err
		}
	}
	return nil, nil, errors.New("save failed: the secret was not created")
}

// secretError explique l'échec le plus courant : sans clé d'instance, ou avec
// un nom déjà pris, l'API répond 500 sans détail.
func secretError(err error) error {
	var failure *apiError
	if errors.As(err, &failure) && failure.status == http.StatusInternalServerError {
		return errors.New("save failed: the instance secret key is not configured, or the name is already used")
	}
	return err
}

func (c *client) secrets(ctx context.Context, req *mcp.CallToolRequest) ([]link, error) {
	var secrets []link
	err := c.getJSON(ctx, req, "/api/secrets", &secrets)
	return secrets, err
}

func (c *client) secretByID(ctx context.Context, req *mcp.CallToolRequest, id uint) (link, error) {
	secrets, err := c.secrets(ctx, req)
	if err != nil {
		return link{}, err
	}
	for _, secret := range secrets {
		if secret.ID == id {
			return secret, nil
		}
	}
	return link{}, fmt.Errorf("secret %d not found", id)
}

// ---- Connecteurs

func (c *client) gitConnector(ctx context.Context, req *mcp.CallToolRequest, in connectorInput) (*mcp.CallToolResult, any, error) {
	const base = "/api/connector/git"
	switch in.Action {
	case "status":
		return c.passthrough(ctx, req, http.MethodGet, base+"/status", nil)
	case "sync":
		return c.passthrough(ctx, req, http.MethodPost, base+"/sync", nil)
	case "enable":
		var body any
		if in.Direction != "" {
			body = map[string]string{"direction": in.Direction}
		}
		return c.passthrough(ctx, req, http.MethodPost, base+"/enable", body)
	}
	return c.connector(ctx, req, base, in)
}

func (c *client) gitlabConnector(ctx context.Context, req *mcp.CallToolRequest, in connectorInput) (*mcp.CallToolResult, any, error) {
	return c.connector(ctx, req, "/api/connector/gitlab", in)
}

// connector traite les actions communes aux deux connecteurs.
func (c *client) connector(ctx context.Context, req *mcp.CallToolRequest, base string, in connectorInput) (*mcp.CallToolResult, any, error) {
	switch in.Action {
	case "get":
		return c.passthrough(ctx, req, http.MethodGet, base, nil)
	case "save", "test":
		if in.Config == nil {
			return nil, nil, errors.New("config is required: read the current one with action get, then send it back whole")
		}
		body := map[string]any{"config": in.Config}
		if in.Credentials != nil {
			body["credentials"] = in.Credentials
		}
		if in.Action == "test" {
			return c.passthrough(ctx, req, http.MethodPost, base+"/test", body)
		}
		return c.passthrough(ctx, req, http.MethodPut, base, body)
	case "enable":
		return c.passthrough(ctx, req, http.MethodPost, base+"/enable", nil)
	case "disable":
		return c.passthrough(ctx, req, http.MethodPost, base+"/disable", nil)
	}
	return nil, nil, fmt.Errorf("unknown action %q", in.Action)
}

func (c *client) gitConflict(ctx context.Context, req *mcp.CallToolRequest, in gitConflictInput) (*mcp.CallToolResult, any, error) {
	path := fmt.Sprintf("/api/connector/git/conflict/%s/%d", url.PathEscape(in.Kind), in.ID)
	if in.Keep == "" {
		return c.passthrough(ctx, req, http.MethodGet, path, nil)
	}
	return c.passthrough(ctx, req, http.MethodPost, path+"/resolve", map[string]string{"keep": in.Keep})
}

// ---- Archives

func (c *client) exportBundle(ctx context.Context, req *mcp.CallToolRequest, in exportBundleInput) (*mcp.CallToolResult, any, error) {
	encoded, err := json.Marshal(map[string]any{"selection": in.Selection, "passphrase": in.Passphrase})
	if err != nil {
		return nil, nil, err
	}
	recorder, err := c.send(ctx, req, http.MethodPost, "/api/export", nil, "application/json", bytes.NewReader(encoded))
	if err != nil {
		return nil, nil, err
	}
	archive := base64.StdEncoding.EncodeToString(recorder.Body.Bytes())
	// Une archive tronquée serait illisible : mieux vaut refuser.
	if len(archive) > maxResultBytes {
		return nil, nil, fmt.Errorf("the archive is too large to be returned (%d bytes): narrow the selection or export from the interface", recorder.Body.Len())
	}
	warnings, _ := strconv.Atoi(recorder.Header().Get("X-Export-Warnings"))
	result, err := jsonResult(map[string]any{"archive_base64": archive, "bytes": recorder.Body.Len(), "warnings": warnings})
	return result, nil, err
}

func (c *client) importBundle(ctx context.Context, req *mcp.CallToolRequest, in importBundleInput) (*mcp.CallToolResult, any, error) {
	archive, err := base64.StdEncoding.DecodeString(strings.TrimSpace(in.Archive))
	if err != nil {
		return nil, nil, fmt.Errorf("archive_base64: %w", err)
	}

	form := &bytes.Buffer{}
	writer := multipart.NewWriter(form)
	part, err := writer.CreateFormFile("file", "bundle.zip")
	if err != nil {
		return nil, nil, err
	}
	if _, err := part.Write(archive); err != nil {
		return nil, nil, err
	}
	path := "/api/import/preview"
	if in.Decisions != nil {
		path = "/api/import/apply"
		decisions, err := encodeFlexible(in.Decisions)
		if err != nil {
			return nil, nil, fmt.Errorf("decisions: %w", err)
		}
		writer.WriteField("decisions", decisions)
		writer.WriteField("passphrase", in.Passphrase)
	}
	if err := writer.Close(); err != nil {
		return nil, nil, err
	}

	recorder, err := c.send(ctx, req, http.MethodPost, path, nil, writer.FormDataContentType(), form)
	if err != nil {
		return nil, nil, err
	}
	return okResult(recorder.Body.Bytes()), nil, nil
}

// ---- Accès à l'API

// passthrough rejoue une route et renvoie sa réponse telle quelle.
func (c *client) passthrough(ctx context.Context, req *mcp.CallToolRequest, method, path string, body any) (*mcp.CallToolResult, any, error) {
	raw, err := c.do(ctx, req, method, path, nil, body)
	if err != nil {
		return nil, nil, err
	}
	return okResult(raw), nil, nil
}

// sendJSON envoie body et décode la réponse dans out.
func (c *client) sendJSON(ctx context.Context, req *mcp.CallToolRequest, method, path string, body, out any) error {
	raw, err := c.do(ctx, req, method, path, nil, body)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("unexpected api response: %s", raw)
	}
	return nil
}

// mustExist vérifie qu'un identifiant figure dans une liste de l'API indexée
// par identifiant (/api/users, /api/groups) : l'API écrit sans le vérifier.
func (c *client) mustExist(ctx context.Context, req *mcp.CallToolRequest, listPath, kind string, id uint) error {
	entities := map[uint]json.RawMessage{}
	if err := c.getJSON(ctx, req, listPath, &entities); err != nil {
		return err
	}
	if _, ok := entities[id]; !ok {
		return fmt.Errorf("%s %d not found", kind, id)
	}
	return nil
}

// okResult renvoie la réponse de l'API, ou un accusé quand elle est vide.
func okResult(raw []byte) *mcp.CallToolResult {
	if len(bytes.TrimSpace(raw)) == 0 {
		return textResult([]byte(`{"status": "OK"}`))
	}
	return textResult(raw)
}

func uintPath(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}

func contains(values []uint, wanted uint) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
