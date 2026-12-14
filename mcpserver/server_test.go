package mcpserver_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datalchemist/apidocs"
	"datalchemist/database"
	"datalchemist/models"
	"datalchemist/routes"
	"datalchemist/utils/token"

	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/viper"
)

var testDatabaseDir string

// La connexion gorm est un singleton : une seule base pour tout le package.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "datalchemist-mcp")
	if err != nil {
		fmt.Println("create test database directory:", err)
		os.Exit(1)
	}
	testDatabaseDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	viper.Set("database", filepath.Join(testDatabaseDir, "test.sqlite"))
	viper.Set("session", 60)
	if err := database.Init(); err != nil {
		t.Fatalf("initialize database: %v", err)
	}
	r := gin.New()
	routes.SetupRoutes(r)
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)
	return server
}

func newUser(t *testing.T, name string, admin bool) uint {
	t.Helper()
	uid := database.UserAdd(models.Users{Name: name, Type: "local"})
	if admin {
		database.RolesAdd(models.Roles{Gid: 1, User: uid})
	}
	return uid
}

func newApiToken(t *testing.T, uid uint, scope string) string {
	t.Helper()
	plain, hash, prefix, err := token.GenerateApiToken()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := database.ApiTokenAdd(models.Api_tokens{User: uid, Name: scope, Hash: hash, Prefix: prefix, Scope: scope}); err != nil {
		t.Fatalf("add token: %v", err)
	}
	return plain
}

type bearer struct {
	value string
}

func (b bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+b.value)
	return http.DefaultTransport.RoundTrip(req)
}

func connect(t *testing.T, server *httptest.Server, raw string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   server.URL + "/mcp",
		HTTPClient: &http.Client{Transport: bearer{raw}},
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

// call appelle un outil et renvoie son texte et s'il est en erreur.
func call(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var text strings.Builder
	for _, content := range result.Content {
		if tc, ok := content.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String(), result.IsError
}

func mustCall(t *testing.T, session *mcp.ClientSession, name string, args map[string]any, out any) {
	t.Helper()
	text, isError := call(t, session, name, args)
	if isError {
		t.Fatalf("%s failed: %s", name, text)
	}
	if out != nil {
		if err := json.Unmarshal([]byte(text), out); err != nil {
			t.Fatalf("%s: decode %q: %v", name, text, err)
		}
	}
}

func TestMcpRequiresAnApiToken(t *testing.T) {
	server := newServer(t)
	uid := newUser(t, "mcp-auth", false)
	session, err := token.GenerateToken(uid)
	if err != nil {
		t.Fatalf("generate session: %v", err)
	}

	for name, header := range map[string]string{
		"no token":      "",
		"session jwt":   "Bearer " + session,
		"unknown token": "Bearer " + token.ApiTokenPrefix + "unknown",
	} {
		t.Run(name, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodPost, server.URL+"/mcp", strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			if header != "" {
				req.Header.Set("Authorization", header)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			res.Body.Close()
			if res.StatusCode != http.StatusUnauthorized {
				t.Fatalf("status = %d", res.StatusCode)
			}
		})
	}
}

func TestMcpAdminContentLifecycle(t *testing.T) {
	server := newServer(t)
	admin := newUser(t, "mcp-admin", true)
	session := connect(t, server, newApiToken(t, admin, models.ApiTokenScopeWrite))

	var me map[string]any
	mustCall(t, session, "whoami", nil, &me)
	if me["name"] != "mcp-admin" || me["admin"] != true || me["token_scope"] != "write" {
		t.Fatalf("whoami = %v", me)
	}

	var base, derived, item, view struct {
		ID uint `json:"id"`
	}
	mustCall(t, session, "save_source", map[string]any{
		"name":   "mcp_base",
		"config": map[string]any{"src": "text", "type": "json", "query": `{"answer": 42}`},
	}, &base)
	mustCall(t, session, "save_source", map[string]any{
		"name":     "mcp_derived",
		"config":   map[string]any{"src": "text", "type": "json", "query": `{"copy": {{ sn.mcp_base.answer }}}`},
		"requires": []uint{base.ID},
	}, &derived)

	t.Run("get_source exposes config and requires", func(t *testing.T) {
		var source struct {
			Config   map[string]any `json:"config"`
			Requires []struct {
				ID uint `json:"id"`
			} `json:"requires"`
		}
		mustCall(t, session, "get_source", map[string]any{"id": "mcp_derived"}, &source)
		if source.Config["src"] != "text" || len(source.Requires) != 1 || source.Requires[0].ID != base.ID {
			t.Fatalf("source = %+v", source)
		}
	})

	t.Run("get_source_data renders dependencies", func(t *testing.T) {
		text, isError := call(t, session, "get_source_data", map[string]any{"id": derived.ID})
		if isError || !strings.Contains(text, "42") {
			t.Fatalf("data = %s", text)
		}
	})

	t.Run("a partial save keeps the other fields", func(t *testing.T) {
		mustCall(t, session, "save_source", map[string]any{"id": base.ID, "name": "mcp_base_renamed"}, nil)
		var source struct {
			Name   string         `json:"name"`
			Config map[string]any `json:"config"`
		}
		mustCall(t, session, "get_source", map[string]any{"id": fmt.Sprint(base.ID)}, &source)
		if source.Name != "mcp_base_renamed" || source.Config["query"] != `{"answer": 42}` {
			t.Fatalf("source = %+v", source)
		}
	})

	t.Run("a duplicate name is reported", func(t *testing.T) {
		text, isError := call(t, session, "save_source", map[string]any{"name": "mcp_derived", "config": "{}"})
		if !isError {
			t.Fatalf("expected an error, got %s", text)
		}
	})

	mustCall(t, session, "save_item", map[string]any{
		"name": "mcp_item", "template": "<b>{{ sn.mcp_derived.copy }}</b>", "sources": []uint{derived.ID},
	}, &item)
	t.Run("item sources are replaced", func(t *testing.T) {
		mustCall(t, session, "save_item", map[string]any{"id": item.ID, "sources": []uint{base.ID}}, nil)
		var got struct {
			Template string `json:"template"`
			Sources  []struct {
				ID uint `json:"id"`
			} `json:"sources"`
		}
		mustCall(t, session, "get_item", map[string]any{"id": fmt.Sprint(item.ID)}, &got)
		if got.Template == "" || len(got.Sources) != 1 || got.Sources[0].ID != base.ID {
			t.Fatalf("item = %+v", got)
		}
	})

	mustCall(t, session, "save_view", map[string]any{
		"name":   "mcp_view",
		"layout": map[string]any{"version": 2, "float": false, "items": []any{map[string]any{"x": 0, "y": 0, "w": 12, "h": 4, "id": "w_0", "itemid": item.ID}}},
	}, &view)
	t.Run("get_view decodes the layout", func(t *testing.T) {
		var got struct {
			Layout map[string]any `json:"layout"`
		}
		mustCall(t, session, "get_view", map[string]any{"id": "mcp_view"}, &got)
		if got.Layout["version"] != float64(2) {
			t.Fatalf("view = %+v", got)
		}
	})

	for _, tc := range []struct {
		tool string
		id   uint
	}{{"delete_view", view.ID}, {"delete_item", item.ID}, {"delete_source", derived.ID}, {"delete_source", base.ID}} {
		mustCall(t, session, tc.tool, map[string]any{"id": tc.id}, nil)
	}
	if text, isError := call(t, session, "get_view", map[string]any{"id": fmt.Sprint(view.ID)}); !isError {
		t.Fatalf("deleted view still readable: %s", text)
	}
}

func TestMcpRespectsScopeAndRights(t *testing.T) {
	server := newServer(t)
	admin := newUser(t, "mcp-admin-readonly", true)
	user := newUser(t, "mcp-user", false)

	t.Run("a read-only token cannot write", func(t *testing.T) {
		session := connect(t, server, newApiToken(t, admin, models.ApiTokenScopeRead))
		if _, isError := call(t, session, "list_sources", nil); isError {
			t.Fatal("an administrator read token must list sources")
		}
		text, isError := call(t, session, "save_source", map[string]any{"name": "mcp_forbidden", "config": "{}"})
		if !isError || !strings.Contains(text, "read-only") {
			t.Fatalf("result = %s", text)
		}
	})

	t.Run("a non administrator cannot read content", func(t *testing.T) {
		session := connect(t, server, newApiToken(t, user, models.ApiTokenScopeWrite))
		text, isError := call(t, session, "list_sources", nil)
		if !isError || !strings.Contains(text, "forbidden") {
			t.Fatalf("result = %s", text)
		}
	})

	t.Run("view ACL apply", func(t *testing.T) {
		id, err := database.ViewAdd(models.Views{Name: "mcp_protected", Protected: true})
		if err != nil || id == 0 {
			t.Fatalf("add view: %d %v", id, err)
		}
		session := connect(t, server, newApiToken(t, user, models.ApiTokenScopeRead))
		if text, isError := call(t, session, "get_view", map[string]any{"id": fmt.Sprint(id)}); !isError {
			t.Fatalf("protected view readable without ACL: %s", text)
		}
		open, _ := database.ViewAdd(models.Views{Name: "mcp_open"})
		if text, isError := call(t, session, "get_view", map[string]any{"id": fmt.Sprint(open)}); isError {
			t.Fatalf("open view not readable: %s", text)
		}
	})
}

// Le guide est servi en outil et en ressource, annoncé dans les instructions,
// et cite chaque outil : un outil ajouté sans être documenté fait échouer le test.
func TestMcpServesTheGuide(t *testing.T) {
	server := newServer(t)
	uid := newUser(t, "mcp-guide", false)
	session := connect(t, server, newApiToken(t, uid, models.ApiTokenScopeRead))
	guide := string(apidocs.Guide())

	if !strings.Contains(session.InitializeResult().Instructions, "get_guide") {
		t.Error("les instructions ne mentionnent pas get_guide")
	}

	t.Run("tool", func(t *testing.T) {
		text, isError := call(t, session, "get_guide", nil)
		if isError || text != guide {
			t.Fatalf("get_guide: isError=%v, %d octets", isError, len(text))
		}
	})

	t.Run("resource", func(t *testing.T) {
		result, err := session.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: "datalchemist://guide"})
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if len(result.Contents) != 1 || result.Contents[0].Text != guide || result.Contents[0].MIMEType != "text/markdown" {
			t.Fatalf("contenu inattendu : %+v", result.Contents)
		}
	})

	t.Run("every tool documented", func(t *testing.T) {
		tools, err := session.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		for _, tool := range tools.Tools {
			if tool.Name != "get_guide" && !strings.Contains(guide, "`"+tool.Name+"`") {
				t.Errorf("l'outil %s n'est pas cité dans le guide", tool.Name)
			}
		}
	})
}
