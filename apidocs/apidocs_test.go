package apidocs_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"

	"datalchemist/apidocs"
	"datalchemist/routes"

	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v2"
)

type operation struct {
	Access string `yaml:"x-access"`
}

type document struct {
	Paths      map[string]map[string]yaml.MapSlice `yaml:"paths"`
	Components map[string]map[string]interface{}   `yaml:"components"`
}

var httpMethods = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true, "options": true}

func loadSpec(t *testing.T) document {
	t.Helper()
	var doc document
	if err := yaml.Unmarshal(apidocs.Spec(), &doc); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	return doc
}

// documented renvoie les opérations de la spec, sous la forme "GET /api/x/{id}".
func documented(doc document) map[string]yaml.MapSlice {
	operations := map[string]yaml.MapSlice{}
	for path, item := range doc.Paths {
		for method, op := range item {
			if httpMethods[method] {
				operations[strings.ToUpper(method)+" "+path] = op
			}
		}
	}
	return operations
}

var ginParam = regexp.MustCompile(`:([A-Za-z_]+)`)

// registered renvoie les routes /api de l'application, au format de la spec.
func registered() map[string]bool {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	routes.SetupRoutes(r)
	found := map[string]bool{}
	for _, route := range r.Routes() {
		if strings.HasPrefix(route.Path, "/api/") {
			found[route.Method+" "+ginParam.ReplaceAllString(route.Path, "{$1}")] = true
		}
	}
	return found
}

// Une route ajoutée sans documentation, ou une documentation restée après la
// suppression d'une route, fait échouer le test.
func TestSpecMatchesRoutes(t *testing.T) {
	ops := documented(loadSpec(t))
	routes := registered()

	var missing, stale []string
	for route := range routes {
		if _, ok := ops[route]; !ok {
			missing = append(missing, route)
		}
	}
	for op := range ops {
		if !routes[op] {
			stale = append(stale, op)
		}
	}
	sort.Strings(missing)
	sort.Strings(stale)
	if len(missing) > 0 {
		t.Errorf("routes absentes de apidocs/openapi.yaml :\n  %s", strings.Join(missing, "\n  "))
	}
	if len(stale) > 0 {
		t.Errorf("opérations documentées sans route :\n  %s", strings.Join(stale, "\n  "))
	}
}

func TestEveryOperationDeclaresItsAccess(t *testing.T) {
	allowed := map[string]bool{"public": true, "user": true, "acl": true, "admin": true}
	for name, op := range documented(loadSpec(t)) {
		var access, operationID string
		for _, field := range op {
			switch field.Key {
			case "x-access":
				access = fmt.Sprint(field.Value)
			case "operationId":
				operationID = fmt.Sprint(field.Value)
			}
		}
		if !allowed[access] {
			t.Errorf("%s : x-access = %q", name, access)
		}
		if operationID == "" {
			t.Errorf("%s : operationId manquant", name)
		}
	}
}

var refPattern = regexp.MustCompile(`\$ref:\s*"#/components/([A-Za-z]+)/([A-Za-z0-9_]+)"`)

// Chaque $ref doit pointer vers un composant déclaré.
func TestRefsResolve(t *testing.T) {
	doc := loadSpec(t)
	for _, match := range refPattern.FindAllStringSubmatch(string(apidocs.Spec()), -1) {
		if _, ok := doc.Components[match[1]][match[2]]; !ok {
			t.Errorf("référence introuvable : #/components/%s/%s", match[1], match[2])
		}
	}
}

var guideRoute = regexp.MustCompile("(GET|POST|PUT|DELETE) (/api/[^\\s`?,)]+)")
var anyParam = regexp.MustCompile(`:[A-Za-z_]+|\{[A-Za-z_]+\}`)

// Le guide cite des routes : chacune doit exister, sinon un script ou une IA
// qui le suit appelle une route disparue.
func TestGuideRoutesExist(t *testing.T) {
	routes := map[string]bool{}
	for route := range registered() {
		routes[anyParam.ReplaceAllString(route, "{}")] = true
	}
	matches := guideRoute.FindAllStringSubmatch(string(apidocs.Guide()), -1)
	if len(matches) == 0 {
		t.Fatal("aucune route trouvée dans le guide")
	}
	for _, match := range matches {
		route := match[1] + " " + anyParam.ReplaceAllString(match[2], "{}")
		if !routes[route] {
			t.Errorf("le guide cite une route inexistante : %s %s", match[1], match[2])
		}
	}
}

func TestGuideHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/guide", apidocs.GuideHandler)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/guide", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/markdown") {
		t.Fatalf("content-type = %q", ct)
	}
	if rec.Body.String() != string(apidocs.Guide()) {
		t.Fatal("le corps n'est pas le guide")
	}
}
