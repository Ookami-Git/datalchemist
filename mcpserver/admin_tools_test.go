package mcpserver_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"datalchemist/database"
	"datalchemist/models"

	"github.com/spf13/viper"
)

func adminSession(t *testing.T, name, scope string) (uint, func(tool string, args map[string]any) (string, bool)) {
	t.Helper()
	server := newServer(t)
	uid := newUser(t, name, true)
	session := connect(t, server, newApiToken(t, uid, scope))
	return uid, func(tool string, args map[string]any) (string, bool) {
		t.Helper()
		return call(t, session, tool, args)
	}
}

func TestMcpParameters(t *testing.T) {
	server := newServer(t)
	admin := newUser(t, "mcp-param-admin", true)
	session := connect(t, server, newApiToken(t, admin, models.ApiTokenScopeWrite))

	menu := "- name: Plan\n  link: /view/1\n  icon: bi bi-diagram-3\n"
	mustCall(t, session, "save_parameter", map[string]any{"name": "menu", "value": menu}, nil)

	var parameters map[string]any
	mustCall(t, session, "get_parameters", nil, &parameters)
	if parameters["menu"] != menu {
		t.Fatalf("menu = %q", parameters["menu"])
	}

	t.Run("the instance key fingerprint is protected", func(t *testing.T) {
		text, isError := call(t, session, "save_parameter", map[string]any{"name": "secret_hash", "value": "x"})
		if !isError {
			t.Fatalf("expected an error, got %s", text)
		}
	})

	t.Run("a read-only token cannot write", func(t *testing.T) {
		readOnly := connect(t, server, newApiToken(t, admin, models.ApiTokenScopeRead))
		if _, isError := call(t, readOnly, "get_parameters", nil); isError {
			t.Fatal("a read token must read the parameters")
		}
		text, isError := call(t, readOnly, "save_parameter", map[string]any{"name": "name", "value": "x"})
		if !isError || !strings.Contains(text, "read-only") {
			t.Fatalf("result = %s", text)
		}
	})

	t.Run("a non administrator cannot administer", func(t *testing.T) {
		user := newUser(t, "mcp-param-user", false)
		plain := connect(t, server, newApiToken(t, user, models.ApiTokenScopeWrite))
		for _, tool := range []string{"get_parameters", "list_users", "list_secrets"} {
			if text, isError := call(t, plain, tool, nil); !isError || !strings.Contains(text, "forbidden") {
				t.Fatalf("%s = %s", tool, text)
			}
		}
		text, isError := call(t, plain, "api_request", map[string]any{"method": "GET", "path": "/api/users"})
		if !isError || !strings.Contains(text, "forbidden") {
			t.Fatalf("api_request = %s", text)
		}
	})
}

func TestMcpUsersGroupsAndAcl(t *testing.T) {
	_, tool := adminSession(t, "mcp-rights-admin", models.ApiTokenScopeWrite)
	must := func(name string, args map[string]any) string {
		t.Helper()
		text, isError := tool(name, args)
		if isError {
			t.Fatalf("%s failed: %s", name, text)
		}
		return text
	}

	if text, isError := tool("save_user", map[string]any{"name": "mcp_nopass"}); !isError {
		t.Fatalf("a local user without password was accepted: %s", text)
	}

	must("save_user", map[string]any{"name": "mcp_created", "password": "Un-mot-de-passe-1"})
	created, err := database.UserGet("mcp_created")
	if err != nil || created.Type != "local" || created.Password == "" || created.Password == "Un-mot-de-passe-1" {
		t.Fatalf("user = %+v, %v", created, err)
	}

	t.Run("a partial user save keeps the other fields", func(t *testing.T) {
		must("save_user", map[string]any{"id": created.ID, "lang": "en"})
		updated, _ := database.UserGet("mcp_created")
		if updated.Lang != "en" || updated.Type != "local" || updated.Password != created.Password {
			t.Fatalf("user = %+v", updated)
		}
		if !strings.Contains(must("list_users", nil), "mcp_created") {
			t.Fatal("list_users does not show the user")
		}
	})

	must("save_group", map[string]any{"name": "mcp_group", "description": "avant"})
	groups, _ := database.GroupsGet()
	var gid uint
	for id, group := range groups {
		if group.Name == "mcp_group" {
			gid = id
		}
	}
	if gid == 0 {
		t.Fatal("group not created")
	}

	t.Run("a partial group save keeps the other fields", func(t *testing.T) {
		must("save_group", map[string]any{"id": gid, "name": "mcp_group_renamed"})
		groups, _ := database.GroupsGet()
		if groups[gid].Name != "mcp_group_renamed" || groups[gid].Description != "avant" {
			t.Fatalf("group = %+v", groups[gid])
		}
	})

	t.Run("membership is idempotent", func(t *testing.T) {
		membership := map[string]any{"user": created.ID, "group": gid, "member": true}
		must("set_membership", membership)
		if text := must("set_membership", membership); !strings.Contains(text, `"changed": false`) {
			t.Fatalf("second add = %s", text)
		}
		roles, _ := database.RolesByUsers()
		if len(roles[int(created.ID)]) != 1 {
			t.Fatalf("roles = %v", roles[int(created.ID)])
		}
		membership["member"] = false
		must("set_membership", membership)
		roles, _ = database.RolesByUsers()
		if len(roles[int(created.ID)]) != 0 {
			t.Fatalf("roles after removal = %v", roles[int(created.ID)])
		}
		if text, isError := tool("set_membership", map[string]any{"user": 99999, "group": gid, "member": true}); !isError {
			t.Fatalf("unknown user accepted: %s", text)
		}
	})

	t.Run("view access", func(t *testing.T) {
		view, err := database.ViewAdd(models.Views{Name: "mcp_acl_view", Protected: true})
		if err != nil || view == 0 {
			t.Fatalf("add view: %d %v", view, err)
		}
		access := map[string]any{"view": view, "group": gid, "allowed": true}
		must("set_view_access", access)
		must("set_view_access", access)
		acl, _ := database.AclList()
		if allowed := acl["views"][fmt.Sprint(view)]["allow_gid"]; len(allowed) != 1 || allowed[0] != gid {
			t.Fatalf("acl = %v", allowed)
		}
		if !strings.Contains(must("list_acl", nil), "allow_gid") {
			t.Fatal("list_acl is empty")
		}
		access["allowed"] = false
		must("set_view_access", access)
		acl, _ = database.AclList()
		if allowed := acl["views"][fmt.Sprint(view)]["allow_gid"]; len(allowed) != 0 {
			t.Fatalf("acl after removal = %v", allowed)
		}
	})

	must("delete_user", map[string]any{"id": created.ID})
	if _, err := database.UserGet("mcp_created"); err == nil {
		t.Fatal("user still exists")
	}
	must("delete_group", map[string]any{"id": gid})
	if text, isError := tool("delete_group", map[string]any{"id": gid}); !isError {
		t.Fatalf("deleting twice succeeded: %s", text)
	}
}

func TestMcpSecrets(t *testing.T) {
	viper.Set("secretkey", "instance-passphrase")
	t.Cleanup(func() { viper.Set("secretkey", "") })
	_, tool := adminSession(t, "mcp-secret-admin", models.ApiTokenScopeWrite)

	if text, isError := tool("save_secret", map[string]any{"name": "mcp_empty", "secret": ""}); !isError {
		t.Fatalf("an empty secret was accepted: %s", text)
	}

	text, isError := tool("save_secret", map[string]any{"name": "mcp_secret", "secret": "valeur-claire"})
	if isError {
		t.Fatalf("save_secret: %s", text)
	}
	if strings.Contains(text, "valeur-claire") {
		t.Fatalf("the value is echoed: %s", text)
	}

	listed, isError := tool("list_secrets", nil)
	if isError || !strings.Contains(listed, "mcp_secret") || strings.Contains(listed, "valeur-claire") {
		t.Fatalf("list_secrets = %s", listed)
	}

	stored, err := database.SecretsGet()
	if err != nil {
		t.Fatalf("read secrets: %v", err)
	}
	var id uint
	for _, secret := range stored {
		if secret.Name == "mcp_secret" {
			id = secret.ID
			if secret.Secret == "" || secret.Secret == "valeur-claire" {
				t.Fatalf("stored value is not encrypted: %q", secret.Secret)
			}
		}
	}
	if id == 0 {
		t.Fatal("secret not stored")
	}

	if text, isError := tool("save_secret", map[string]any{"id": id, "secret": "autre"}); isError {
		t.Fatalf("update: %s", text)
	}
	if text, isError := tool("save_secret", map[string]any{"id": 99999, "secret": "autre"}); !isError {
		t.Fatalf("unknown secret accepted: %s", text)
	}
	if text, isError := tool("delete_secret", map[string]any{"id": id}); isError {
		t.Fatalf("delete: %s", text)
	}
	if listed, _ := tool("list_secrets", nil); strings.Contains(listed, "mcp_secret") {
		t.Fatalf("secret still listed: %s", listed)
	}
}

func TestMcpApiRequest(t *testing.T) {
	_, tool := adminSession(t, "mcp-api-admin", models.ApiTokenScopeWrite)

	view, err := database.ViewAdd(models.Views{Name: "mcp_api_view"})
	if err != nil || view == 0 {
		t.Fatalf("add view: %d %v", view, err)
	}

	t.Run("replays an api route", func(t *testing.T) {
		text, isError := tool("api_request", map[string]any{"method": "get", "path": "/api/views"})
		if isError || !strings.Contains(text, "mcp_api_view") {
			t.Fatalf("result = %s", text)
		}
		text, isError = tool("api_request", map[string]any{"method": "POST", "path": fmt.Sprintf("/api/view/%d/duplicate", view)})
		if isError {
			t.Fatalf("duplicate = %s", text)
		}
		views, _ := tool("list_views", nil)
		if strings.Count(views, "mcp_api_view") != 2 {
			t.Fatalf("views = %s", views)
		}
	})

	t.Run("only api routes", func(t *testing.T) {
		for _, path := range []string{"/mcp", "http://example.com/api/views", "/api/../mcp", "api/views"} {
			if text, isError := tool("api_request", map[string]any{"method": "GET", "path": path}); !isError {
				t.Errorf("%s accepted: %s", path, text)
			}
		}
		if text, isError := tool("api_request", map[string]any{"method": "PATCH", "path": "/api/views"}); !isError {
			t.Errorf("PATCH accepted: %s", text)
		}
	})

	t.Run("session only routes stay closed", func(t *testing.T) {
		text, isError := tool("api_request", map[string]any{"method": "GET", "path": "/api/user/tokens"})
		if !isError || !strings.Contains(text, "session") {
			t.Fatalf("result = %s", text)
		}
	})
}

func TestMcpConnectorsAndBundles(t *testing.T) {
	_, tool := adminSession(t, "mcp-bundle-admin", models.ApiTokenScopeWrite)

	t.Run("connectors", func(t *testing.T) {
		for _, name := range []string{"git_connector", "gitlab_connector"} {
			text, isError := tool(name, map[string]any{"action": "get"})
			if isError || !strings.Contains(text, "settings") {
				t.Fatalf("%s get = %s", name, text)
			}
			if text, isError := tool(name, map[string]any{"action": "explode"}); !isError {
				t.Fatalf("%s accepted an unknown action: %s", name, text)
			}
			if text, isError := tool(name, map[string]any{"action": "save"}); !isError {
				t.Fatalf("%s saved without config: %s", name, text)
			}
		}
		if text, isError := tool("git_connector", map[string]any{"action": "status"}); isError {
			t.Fatalf("status = %s", text)
		}
		if text, isError := tool("git_conflict", map[string]any{"kind": "source", "id": 99999}); !isError {
			t.Fatalf("unknown conflict readable: %s", text)
		}
	})

	t.Run("export then import", func(t *testing.T) {
		if text, isError := tool("save_source", map[string]any{
			"name": "mcp_bundled", "config": map[string]any{"src": "text", "type": "json", "query": `{"a": 1}`},
		}); isError {
			t.Fatalf("save_source: %s", text)
		}

		var exported struct {
			Archive string `json:"archive_base64"`
			Bytes   int    `json:"bytes"`
		}
		text, isError := tool("export_bundle", map[string]any{
			"selection": map[string]any{"sources": []string{"mcp_bundled"}},
		})
		if isError {
			t.Fatalf("export_bundle: %s", text)
		}
		if err := json.Unmarshal([]byte(text), &exported); err != nil || exported.Archive == "" || exported.Bytes == 0 {
			t.Fatalf("export = %+v", exported)
		}

		preview, isError := tool("import_bundle", map[string]any{"archive_base64": exported.Archive})
		if isError || !strings.Contains(preview, "mcp_bundled") {
			t.Fatalf("preview = %s", preview)
		}

		report, isError := tool("import_bundle", map[string]any{
			"archive_base64": exported.Archive,
			"decisions":      []map[string]any{{"type": "source", "name": "mcp_bundled", "action": "create", "as": "mcp_bundled_copy"}},
		})
		if isError {
			t.Fatalf("apply = %s", report)
		}
		if sources, _ := tool("list_sources", nil); !strings.Contains(sources, "mcp_bundled_copy") {
			t.Fatalf("sources = %s", sources)
		}

		if text, isError := tool("import_bundle", map[string]any{"archive_base64": "pas du base64 !"}); !isError {
			t.Fatalf("garbage accepted: %s", text)
		}
	})
}
