package gitlabauth

import (
	"errors"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datalchemist/database"
	"datalchemist/models"

	"github.com/spf13/viper"
)

var testDatabaseDir string

// La connexion gorm est un singleton : le premier chemin ouvert vaut pour tout
// le package.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "datalchemist-gitlabauth")
	if err != nil {
		fmt.Println("create test database directory:", err)
		os.Exit(1)
	}
	testDatabaseDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func setupTestDatabase(t *testing.T) {
	t.Helper()
	viper.Set("database", filepath.Join(testDatabaseDir, "test.sqlite"))
	viper.Set("secretkey", "instance-passphrase")
	if err := database.Init(); err != nil {
		t.Fatalf("initialize database: %v", err)
	}
	db, err := database.OpenGorm()
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"users", "roles", "group_links", "connectors"} {
		if err := db.Exec("DELETE FROM " + table).Error; err != nil {
			t.Fatalf("clear %s: %v", table, err)
		}
	}
	if err := db.Exec("DELETE FROM groups WHERE id > 1").Error; err != nil {
		t.Fatalf("clear groups: %v", err)
	}
}

// gitlabStub simule les trois endpoints dont le connecteur a besoin. Chaque
// champ permet à un test de dévier une réponse.
type gitlabStub struct {
	server *httptest.Server

	code         string
	accessToken  string
	tokenForm    url.Values
	userinfo     map[string]interface{}
	groupPages   [][]map[string]interface{}
	groupsStatus int
	groupsQuery  []url.Values
}

func newGitlabStub(t *testing.T) *gitlabStub {
	t.Helper()
	stub := &gitlabStub{
		code:        "the-code",
		accessToken: "the-token",
		userinfo: map[string]interface{}{
			"sub":                "12",
			"preferred_username": "chloe",
			"email":              "chloe@example.test",
			"name":               "Chloé",
			"groups":             []string{"datalchemist", "datalchemist/core"},
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{
			"issuer":                 stub.server.URL,
			"authorization_endpoint": stub.server.URL + "/oauth/authorize",
		})
	})
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		stub.tokenForm = r.PostForm
		if r.PostForm.Get("code") != stub.code {
			writeJSON(w, map[string]string{"error": "invalid_grant", "error_description": "code inconnu"})
			return
		}
		writeJSON(w, map[string]string{"access_token": stub.accessToken, "token_type": "bearer"})
	})
	mux.HandleFunc("/oauth/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+stub.accessToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeJSON(w, stub.userinfo)
	})
	mux.HandleFunc("/api/v4/groups", func(w http.ResponseWriter, r *http.Request) {
		if stub.groupsStatus != 0 {
			w.WriteHeader(stub.groupsStatus)
			return
		}
		stub.groupsQuery = append(stub.groupsQuery, r.URL.Query())
		page := 1
		if raw := r.URL.Query().Get("page"); raw != "" {
			fmt.Sscanf(raw, "%d", &page)
		}
		if page-1 < len(stub.groupPages) {
			writeJSON(w, stub.groupPages[page-1])
			return
		}
		writeJSON(w, []map[string]interface{}{})
	})

	stub.server = httptest.NewServer(mux)
	t.Cleanup(stub.server.Close)
	return stub
}

func writeJSON(w http.ResponseWriter, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

// configuredService retourne un service activé, pointant le stub.
func configuredService(t *testing.T, stub *gitlabStub, cfg Config) *Service {
	t.Helper()
	service := NewService()
	cfg.URL = stub.server.URL
	cfg.AutoCreate = true
	if cfg.ClientID == "" {
		cfg.ClientID = "client-id"
	}
	if err := service.Save(cfg, CredentialsPatch{ClientSecret: stringPtr("client-secret")}); err != nil {
		t.Fatalf("save configuration: %v", err)
	}
	if _, err := service.Enable(); err != nil {
		t.Fatalf("enable connector: %v", err)
	}
	return service
}

func stringPtr(value string) *string { return &value }

func newGroup(t *testing.T, name string) uint {
	t.Helper()
	gid := database.GroupAdd(models.Groups{Name: name})
	if gid == 0 {
		t.Fatalf("create group %s", name)
	}
	return gid
}

func linkGroup(t *testing.T, gid uint, externalID, externalPath string) {
	t.Helper()
	if _, err := database.GroupLinkAdd(models.Group_links{
		Connector:    Connector,
		Gid:          gid,
		ExternalID:   externalID,
		ExternalPath: externalPath,
	}); err != nil {
		t.Fatalf("link group %d: %v", gid, err)
	}
}

func userGroups(t *testing.T, uid uint) []uint {
	t.Helper()
	db, err := database.OpenGorm()
	if err != nil {
		t.Fatal(err)
	}
	roles := []models.Roles{}
	if err := db.Where("user = ?", uid).Order("gid").Find(&roles).Error; err != nil {
		t.Fatalf("read roles: %v", err)
	}
	gids := []uint{}
	for _, role := range roles {
		gids = append(gids, role.Gid)
	}
	return gids
}

func TestMatchPairsByIdOrPath(t *testing.T) {
	links := []models.Group_links{
		{Gid: 2, ExternalID: "45"},
		{Gid: 3, ExternalPath: "Datalchemist/Core"},
		{Gid: 4, ExternalPath: "autre/groupe"},
		{Gid: 5, ExternalID: "99", ExternalPath: "datalchemist"},
	}
	identity := Identity{
		GroupIDs:   []string{"45"},
		GroupPaths: []string{"datalchemist", "datalchemist/core"},
	}

	granted := Match(links, identity)
	if fmt.Sprint(granted) != "[2 3 5]" {
		t.Fatalf("groupes accordés inattendus : %v", granted)
	}
}

func TestAuthenticateCreatesAccountAndSyncsRoles(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	service := configuredService(t, stub, Config{})

	core := newGroup(t, "core")
	readers := newGroup(t, "readers")
	manual := newGroup(t, "ops")
	linkGroup(t, core, "", "datalchemist/core")
	linkGroup(t, readers, "", "datalchemist")

	user, err := service.Authenticate(context.Background(), stub.code, "verifier", "https://app.test/api/auth/gitlab/callback")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if user.Name != "chloe" || user.Type != UserType {
		t.Fatalf("compte inattendu : %+v", user)
	}
	if got := userGroups(t, user.ID); fmt.Sprint(got) != fmt.Sprint([]uint{core, readers}) {
		t.Fatalf("appartenances inattendues : %v", got)
	}

	// Le verifier PKCE et l'adresse de retour sont bien transmis à GitLab.
	if stub.tokenForm.Get("code_verifier") != "verifier" {
		t.Fatalf("code_verifier manquant : %v", stub.tokenForm)
	}
	if stub.tokenForm.Get("redirect_uri") != "https://app.test/api/auth/gitlab/callback" {
		t.Fatalf("redirect_uri inattendue : %s", stub.tokenForm.Get("redirect_uri"))
	}
	if stub.tokenForm.Get("client_secret") != "client-secret" {
		t.Fatal("le secret d'application n'a pas été envoyé")
	}

	// Une appartenance attribuée à la main sur un groupe non mappé survit à la
	// connexion suivante, contrairement à celle d'un groupe mappé qui a disparu
	// côté GitLab.
	database.RolesAdd(models.Roles{Gid: manual, User: user.ID})
	stub.userinfo["groups"] = []string{"datalchemist/core"}
	if _, err := service.Authenticate(context.Background(), stub.code, "verifier", ""); err != nil {
		t.Fatalf("second authenticate: %v", err)
	}
	expected := []uint{core, manual}
	if core > manual {
		expected = []uint{manual, core}
	}
	if got := userGroups(t, user.ID); fmt.Sprint(got) != fmt.Sprint(expected) {
		t.Fatalf("resynchronisation inattendue : %v", got)
	}
}

func TestAuthenticateCreatesAccountOnlyWhenAllowed(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	service := configuredService(t, stub, Config{})
	core := newGroup(t, "core")
	linkGroup(t, core, "", "datalchemist/core")

	if err := service.Save(Config{URL: stub.server.URL, ClientID: "client-id"}, CredentialsPatch{}); err != nil {
		t.Fatalf("save: %v", err)
	}
	// Création désactivée : un inconnu est refusé, même membre d'un groupe lié.
	if _, err := service.Authenticate(context.Background(), stub.code, "verifier", ""); !errors.Is(err, ErrNoAccount) {
		t.Fatalf("refus attendu sans création automatique, obtenu %v", err)
	}
	if _, err := database.UserGet("chloe"); err == nil {
		t.Fatal("aucun compte ne doit être créé quand la création est désactivée")
	}

	// Un compte GitLab déclaré à la main se connecte et reçoit ses groupes.
	uid := database.UserAdd(models.Users{Name: "chloe", Type: UserType})
	user, err := service.Authenticate(context.Background(), stub.code, "verifier", "")
	if err != nil || user.ID != uid {
		t.Fatalf("compte déclaré à la main : %+v (%v)", user, err)
	}
	if got := userGroups(t, uid); fmt.Sprint(got) != fmt.Sprint([]uint{core}) {
		t.Fatalf("appartenances inattendues : %v", got)
	}

	// Une configuration d'avant l'option créait toujours les comptes.
	if _, err := database.ConnectorSave(models.Connectors{Type: Connector, Config: `{"url":"https://gitlab.test"}`}); err != nil {
		t.Fatalf("save legacy row: %v", err)
	}
	legacy := NewService()
	if err := legacy.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if !legacy.Settings().Config.AutoCreate {
		t.Fatal("une configuration sans l'option doit garder la création automatique")
	}
}

func TestAuthenticateRefusesWithoutMappedGroup(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	service := configuredService(t, stub, Config{})

	// Un groupe local existe, mais il n'est lié à aucun groupe de cet
	// utilisateur.
	linkGroup(t, newGroup(t, "core"), "", "autre/groupe")

	if _, err := service.Authenticate(context.Background(), stub.code, "verifier", ""); err == nil {
		t.Fatal("la connexion doit être refusée sans groupe lié")
	}
	if _, err := database.UserGet("chloe"); err == nil {
		t.Fatal("aucun compte ne doit être créé quand la connexion est refusée")
	}
}

func TestAuthenticateNeverCreatesLocalGroups(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	service := configuredService(t, stub, Config{})

	core := newGroup(t, "core")
	linkGroup(t, core, "", "datalchemist/core")

	before, err := database.GroupsGet()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(context.Background(), stub.code, "verifier", ""); err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	after, err := database.GroupsGet()
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("le connecteur a créé des groupes : %d puis %d", len(before), len(after))
	}
}

func TestAuthenticateRefusesAccountOfAnotherType(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	service := configuredService(t, stub, Config{})
	linkGroup(t, newGroup(t, "core"), "", "datalchemist/core")

	if id := database.UserAdd(models.Users{Name: "chloe", Type: "local", Password: "hash"}); id == 0 {
		t.Fatal("create local user")
	}

	_, err := service.Authenticate(context.Background(), stub.code, "verifier", "")
	if err == nil || !strings.Contains(err.Error(), ErrNameTaken.Error()) {
		t.Fatalf("un compte local ne doit pas être repris par GitLab : %v", err)
	}
}

func TestAuthenticateReadsGroupsFromApiWithPagination(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)

	first := []map[string]interface{}{}
	for index := 0; index < groupsPerPage; index++ {
		first = append(first, map[string]interface{}{"id": 1000 + index, "full_path": fmt.Sprintf("groupe/%d", index)})
	}
	stub.groupPages = [][]map[string]interface{}{
		first,
		{{"id": 45, "full_path": "datalchemist/core"}},
	}
	// Les claims ne citent pas ce groupe : seul l'appel API peut l'accorder.
	stub.userinfo["groups"] = []string{}

	service := configuredService(t, stub, Config{UseAPI: true, MinAccessLevel: 30})
	core := newGroup(t, "core")
	linkGroup(t, core, "45", "")

	user, err := service.Authenticate(context.Background(), stub.code, "verifier", "")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if got := userGroups(t, user.ID); fmt.Sprint(got) != fmt.Sprint([]uint{core}) {
		t.Fatalf("appartenances inattendues : %v", got)
	}
	if len(stub.groupsQuery) != 2 {
		t.Fatalf("la pagination doit s'arrêter à la page incomplète : %d appels", len(stub.groupsQuery))
	}
	if stub.groupsQuery[0].Get("min_access_level") != "30" {
		t.Fatalf("min_access_level non transmis : %v", stub.groupsQuery[0])
	}
}

func TestAuthenticateFailsLoudlyWhenApiIsRefused(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	stub.groupsStatus = http.StatusForbidden

	service := configuredService(t, stub, Config{UseAPI: true})
	// Le mapping par chemin correspondrait aux claims : le connecteur ne doit
	// pas s'y rabattre en silence, sinon un mapping par identifiant perdrait
	// ses accès sans explication.
	linkGroup(t, newGroup(t, "core"), "", "datalchemist/core")

	_, err := service.Authenticate(context.Background(), stub.code, "verifier", "")
	if err == nil || !strings.Contains(err.Error(), "read_api") {
		t.Fatalf("un refus de l'API doit être rendu tel quel : %v", err)
	}
}

func TestClaimsFilteredByMinAccessLevel(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	stub.userinfo["groups"] = []string{"lecture/seule", "datalchemist/core"}
	stub.userinfo["https://gitlab.org/claims/groups/developer"] = []string{"datalchemist/core"}
	stub.userinfo["https://gitlab.org/claims/groups/owner"] = []string{"datalchemist"}

	service := configuredService(t, stub, Config{MinAccessLevel: 30})
	readers := newGroup(t, "readers")
	linkGroup(t, readers, "", "lecture/seule")
	core := newGroup(t, "core")
	linkGroup(t, core, "", "datalchemist/core")

	user, err := service.Authenticate(context.Background(), stub.code, "verifier", "")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	// « lecture/seule » n'apparaît que dans groups : sous Developer, elle ne
	// doit pas donner accès.
	if got := userGroups(t, user.ID); fmt.Sprint(got) != fmt.Sprint([]uint{core}) {
		t.Fatalf("appartenances inattendues : %v", got)
	}
}

func TestAuthorizeURLCarriesPkceAndScopes(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	service := configuredService(t, stub, Config{UseAPI: true})

	address, state, verifier, err := service.Begin("https://app.test/api/auth/gitlab/callback")
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if state == "" || verifier == "" || state == verifier {
		t.Fatalf("state et verifier doivent être distincts et non vides : %q %q", state, verifier)
	}
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if query.Get("code_challenge_method") != "S256" {
		t.Fatalf("PKCE attendu en S256 : %v", query)
	}
	if query.Get("code_challenge") != challenge(verifier) {
		t.Fatal("le challenge ne correspond pas au verifier")
	}
	if query.Get("code_challenge") == verifier {
		t.Fatal("le verifier ne doit pas quitter le serveur")
	}
	if query.Get("scope") != "openid profile email read_api" {
		t.Fatalf("scopes inattendus : %s", query.Get("scope"))
	}
	if query.Get("state") != state || query.Get("redirect_uri") != "https://app.test/api/auth/gitlab/callback" {
		t.Fatalf("paramètres d'autorisation inattendus : %v", query)
	}
}

func TestBeginRefusesWhenDisabledOrIncomplete(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)

	service := NewService()
	if _, _, _, err := service.Begin(""); err != ErrNotEnabled {
		t.Fatalf("un connecteur non activé doit refuser : %v", err)
	}

	// Activer sans secret d'application est refusé, la configuration seule ne
	// suffit pas.
	if err := service.Save(Config{URL: stub.server.URL, ClientID: "client-id"}, CredentialsPatch{}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := service.Enable(); err != ErrNoClientSecret {
		t.Fatalf("activation sans secret : %v", err)
	}
}

func TestSettingsNeverExposeTheClientSecret(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	service := configuredService(t, stub, Config{})

	settings := service.Settings()
	if !settings.HasClientSecret {
		t.Fatal("la présence du secret doit être signalée")
	}
	encoded, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "client-secret") {
		t.Fatalf("le secret d'application ne doit pas sortir : %s", encoded)
	}

	// Rechargé depuis la base, le secret est déchiffré ; la ligne stockée, elle,
	// ne le contient pas en clair.
	reloaded := NewService()
	if err := reloaded.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if !reloaded.Settings().HasClientSecret {
		t.Fatal("le secret doit survivre au rechargement")
	}
	row, err := database.ConnectorGet(Connector)
	if err != nil {
		t.Fatal(err)
	}
	if row.Credentials == "" || strings.Contains(row.Credentials, "client-secret") {
		t.Fatalf("le secret doit être chiffré en base : %q", row.Credentials)
	}
}

func TestSaveKeepsSecretUntilExplicitlyCleared(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	service := configuredService(t, stub, Config{})

	// Un patch vide laisse le secret en place.
	if err := service.Save(Config{URL: stub.server.URL, ClientID: "client-id", MinAccessLevel: 30}, CredentialsPatch{}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if !service.Settings().HasClientSecret {
		t.Fatal("un patch vide ne doit pas effacer le secret")
	}
	if service.Settings().Config.MinAccessLevel != 30 {
		t.Fatal("la configuration doit être enregistrée")
	}

	// L'effacer désactive de fait le connecteur : autant le refuser tant qu'il
	// est activé.
	if err := service.Save(Config{URL: stub.server.URL, ClientID: "client-id"}, CredentialsPatch{ClientSecret: stringPtr("")}); err != ErrNoClientSecret {
		t.Fatalf("effacement du secret sur un connecteur activé : %v", err)
	}
}

func TestNormalizedRejectsUnknownAccessLevel(t *testing.T) {
	cfg := Config{URL: "https://gitlab.test/", MinAccessLevel: 33}.normalized()
	if cfg.URL != "https://gitlab.test" {
		t.Fatalf("URL non normalisée : %s", cfg.URL)
	}
	if cfg.MinAccessLevel != 0 {
		t.Fatalf("un niveau d'accès inconnu doit retomber à zéro : %d", cfg.MinAccessLevel)
	}
}

func TestTestProbesOpenIdDiscovery(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	service := NewService()

	probe, err := service.Test(context.Background(), Config{URL: stub.server.URL}, CredentialsPatch{})
	if err != nil {
		t.Fatalf("test: %v", err)
	}
	if !probe.Reachable || probe.Issuer != stub.server.URL {
		t.Fatalf("sonde inattendue : %+v", probe)
	}

	probe, err = service.Test(context.Background(), Config{URL: stub.server.URL + "/absent"}, CredentialsPatch{})
	if err != nil {
		t.Fatalf("test: %v", err)
	}
	if probe.Reachable {
		t.Fatal("une instance qui ne répond pas ne doit pas être joignable")
	}
}
