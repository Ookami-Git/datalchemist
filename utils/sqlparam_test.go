package utils

import (
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"datalchemist/database"
	"datalchemist/models"
	"datalchemist/utils/progress"
)

// seedPeople crée une base sqlite de test et retourne son chemin.
func seedPeople(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "people.sqlite")
	seed, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer seed.Close()
	for _, statement := range []string{
		`CREATE TABLE people (name TEXT, age INTEGER)`,
		`INSERT INTO people VALUES ('Ada', 36), ('Alan', 41), ('O''Brien', 52)`,
	} {
		if _, err := seed.Exec(statement); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	return path
}

func databaseSource(path, query string) map[string]interface{} {
	return map[string]interface{}{"src": "database", "type": "sqlite", "path": path, "query": query}
}

func names(t *testing.T, value interface{}) []string {
	t.Helper()
	rows, ok := value.([]map[string]interface{})
	if !ok && value != nil {
		t.Fatalf("résultat inattendu : %#v", value)
	}
	result := []string{}
	for _, row := range rows {
		result = append(result, fmt.Sprint(row["name"]))
	}
	return result
}

func TestRenderSourceBindsParams(t *testing.T) {
	data := map[string]interface{}{"get": url.Values{"name": {"Ada"}, "age": {"40"}}}

	rendered, err := renderSource(databaseSource("db", "SELECT * FROM people WHERE name = {{ get.name[0] | param }} AND age < {{ get.age[0] | int | param }}"), data)
	if err != nil {
		t.Fatalf("renderSource: %v", err)
	}
	if rendered["query"] != "SELECT * FROM people WHERE name = ? AND age < ?" {
		t.Errorf("query = %q", rendered["query"])
	}
	// Le type de la valeur est conservé : `| int` lie un entier.
	args := rendered[sqlArgsKey].([]interface{})
	if len(args) != 2 || args[0] != "Ada" || fmt.Sprint(args[1]) != "40" || reflect.ValueOf(args[1]).Kind() == reflect.String {
		t.Errorf("args = %#v", args)
	}

	// PostgreSQL numérote ses marqueurs.
	source := databaseSource("db", "SELECT {{ get.name[0] | param }}, {{ get.age[0] | param }}")
	source["type"] = "postgres"
	rendered, err = renderSource(source, data)
	if err != nil {
		t.Fatalf("renderSource postgres: %v", err)
	}
	if rendered["query"] != "SELECT $1, $2" {
		t.Errorf("query postgres = %q", rendered["query"])
	}

	// Sans `param`, la requête est rendue comme avant, sans argument.
	rendered, err = renderSource(databaseSource("db", "SELECT * FROM people WHERE name = '{{ get.name[0] }}'"), data)
	if err != nil {
		t.Fatalf("renderSource sans param: %v", err)
	}
	if rendered["query"] != "SELECT * FROM people WHERE name = 'Ada'" {
		t.Errorf("query sans param = %q", rendered["query"])
	}
	if _, present := rendered[sqlArgsKey]; present {
		t.Errorf("aucun argument attendu : %#v", rendered[sqlArgsKey])
	}
	// Le contexte de l'appelant ne garde pas trace du collecteur.
	if _, present := data[sqlParamsKey]; present {
		t.Error("le collecteur ne doit pas fuir dans le contexte de l'appelant")
	}
}

// Une liste produit un marqueur par élément, y compris dans une boucle `for`
// où le contexte de rendu est hérité.
func TestRenderSourceBindsListsAndLoops(t *testing.T) {
	data := map[string]interface{}{"get": url.Values{"name": {"Ada", "Alan"}}}

	rendered, err := renderSource(databaseSource("db", "SELECT * FROM people WHERE name IN ({{ get.name | param }})"), data)
	if err != nil {
		t.Fatalf("liste : %v", err)
	}
	if rendered["query"] != "SELECT * FROM people WHERE name IN (?, ?)" {
		t.Errorf("query liste = %q", rendered["query"])
	}
	if args := rendered[sqlArgsKey].([]interface{}); len(args) != 2 || args[0] != "Ada" || args[1] != "Alan" {
		t.Errorf("args liste = %#v", args)
	}

	rendered, err = renderSource(databaseSource("db", "SELECT 1 WHERE 1=0{% for n in get.name %} OR name = {{ n | param }}{% endfor %}"), data)
	if err != nil {
		t.Fatalf("boucle : %v", err)
	}
	if rendered["query"] != "SELECT 1 WHERE 1=0 OR name = ? OR name = ?" {
		t.Errorf("query boucle = %q", rendered["query"])
	}
	if args := rendered[sqlArgsKey].([]interface{}); len(args) != 2 || args[1] != "Alan" {
		t.Errorf("args boucle = %#v", args)
	}

	if _, err := renderSource(databaseSource("db", "SELECT 1 WHERE name IN ({{ get.absent | default([]) | param }})"), data); err == nil {
		t.Error("une liste vide doit être refusée : `IN ()` n'est pas du SQL valide")
	}
	if _, err := renderSource(databaseSource("db", "SELECT {{ get | param }}"), data); err == nil {
		t.Error("une valeur non scalaire doit être refusée")
	}
}

// `param` n'a de sens que dans la requête d'une base de données : ailleurs, la
// source échoue au lieu d'insérer un marqueur dans une URL ou un chemin.
func TestRenderSourceRejectsParamOutsideQuery(t *testing.T) {
	data := map[string]interface{}{"get": url.Values{"name": {"Ada"}}}

	misuses := map[string]map[string]interface{}{
		"chaîne de connexion": {"src": "database", "type": "sqlite", "path": "{{ get.name[0] | param }}", "query": "SELECT 1"},
		"url":                 {"src": "url", "type": "json", "path": "http://example.invalid/{{ get.name[0] | param }}"},
		"texte":               {"src": "text", "type": "text", "query": "{{ get.name[0] | param }}"},
	}
	for name, source := range misuses {
		if _, err := renderSource(source, data); err == nil || !strings.Contains(err.Error(), "param") {
			t.Errorf("%s : erreur attendue, reçu %v", name, err)
		}
	}
}

// Les règles GET ne sont pas des gabarits : un motif qui ressemble à du gonja
// ne doit pas être rendu, ni faire échouer la source.
func TestRenderSourceLeavesRulesUnrendered(t *testing.T) {
	source := map[string]interface{}{
		"src": "text", "type": "text", "query": "ok",
		sourceKeyGetRules:  map[string]interface{}{"x": map[string]interface{}{"pattern": "{{ broken"}},
		sourceKeyGetStrict: true,
	}
	rendered, err := renderSource(source, map[string]interface{}{})
	if err != nil {
		t.Fatalf("renderSource: %v", err)
	}
	if _, present := rendered[sourceKeyGetRules]; present {
		t.Errorf("les règles ne doivent pas figurer dans la définition rendue : %#v", rendered)
	}
	if rendered["query"] != "ok" {
		t.Errorf("query = %#v", rendered["query"])
	}
}

// Le cas qui motive le filtre : une valeur hostile, insérée directement, change
// le sens de la requête ; liée, elle n'est qu'une donnée.
func TestParamNeutralisesInjection(t *testing.T) {
	path := seedPeople(t)
	hostile := map[string]interface{}{"get": url.Values{"name": {"' OR '1'='1"}}}

	load := func(query string, data map[string]interface{}) []string {
		t.Helper()
		rendered, err := renderSource(databaseSource(path, query), data)
		if err != nil {
			t.Fatalf("renderSource: %v", err)
		}
		value, err := GetSourceContent(rendered)
		if err != nil {
			t.Fatalf("GetSourceContent: %v", err)
		}
		return names(t, value)
	}

	// Sans protection, l'injection renvoie toute la table : c'est le
	// comportement historique, conservé pour les sources existantes.
	if got := load("SELECT name FROM people WHERE name = '{{ get.name[0] }}' ORDER BY name", hostile); len(got) != 3 {
		t.Fatalf("sans param, l'injection devrait renvoyer toute la table : %v", got)
	}
	// Liée, la même valeur ne correspond à aucune ligne.
	if got := load("SELECT name FROM people WHERE name = {{ get.name[0] | param }} ORDER BY name", hostile); len(got) != 0 {
		t.Fatalf("avec param, l'injection ne doit rien renvoyer : %v", got)
	}

	// Une apostrophe légitime fonctionne sans échappement.
	legit := map[string]interface{}{"get": url.Values{"name": {"O'Brien"}, "age": {"40"}, "names": {"Ada", "Alan"}}}
	if got := load("SELECT name FROM people WHERE name = {{ get.name[0] | param }}", legit); !reflect.DeepEqual(got, []string{"O'Brien"}) {
		t.Errorf("apostrophe légitime : %v", got)
	}
	if got := load("SELECT name FROM people WHERE age > {{ get.age[0] | int | param }} ORDER BY name", legit); !reflect.DeepEqual(got, []string{"Alan", "O'Brien"}) {
		t.Errorf("entier lié : %v", got)
	}
	if got := load("SELECT name FROM people WHERE name IN ({{ get.names | param }}) ORDER BY name", legit); !reflect.DeepEqual(got, []string{"Ada", "Alan"}) {
		t.Errorf("liste liée : %v", got)
	}
	if got := load("SELECT name FROM people WHERE name LIKE {{ ('%' ~ get.name[0] ~ '%') | param }}", map[string]interface{}{"get": url.Values{"name": {"la"}}}); !reflect.DeepEqual(got, []string{"Alan"}) {
		t.Errorf("LIKE lié : %v", got)
	}
}

// De bout en bout, y compris dans une source qui boucle : chaque itération a
// son propre collecteur, les itérations tournant en parallèle.
func TestRunPlanBindsParams(t *testing.T) {
	setupTestDatabase(t)
	path := seedPeople(t)

	baseID := createSource(t, "param_base", `{"src":"text","type":"json","query":"[\"Ada\",\"x' OR '1'='1\",\"Alan\"]"}`)
	loopedID := createSource(t, "param_looped", fmt.Sprintf(
		`{"src":"database","type":"sqlite","path":%q,"query":"SELECT name FROM people WHERE name = {{ item | param }}","loop":"sn.param_base"}`, path))
	singleID := createSource(t, "param_single", fmt.Sprintf(
		`{"src":"database","type":"sqlite","path":%q,"query":"SELECT name FROM people WHERE name = {{ get.name[0] | param }}"}`, path))
	misuseID := createSource(t, "param_misuse", `{"src":"text","type":"text","query":"{{ get.name[0] | param }}"}`)
	itemID := createItem(t, "param_item", baseID, loopedID, singleID, misuseID)
	database.SourceAddRequire(models.Source_require{Source: loopedID, Require: baseID})

	plan, err := PlanForItem(fmt.Sprint(itemID))
	if err != nil {
		t.Fatalf("plan item: %v", err)
	}
	tracker := progress.New()
	data := newTestData()
	data["get"] = url.Values{"name": {"O'Brien"}}
	RunPlan(plan, &data, tracker, nil)
	sn := data["sn"].(map[string]interface{})

	if got := names(t, sn["param_single"]); !reflect.DeepEqual(got, []string{"O'Brien"}) {
		t.Errorf("source simple = %v", got)
	}
	looped, ok := sn["param_looped"].([]interface{})
	if !ok || len(looped) != 3 {
		t.Fatalf("source en boucle = %#v", sn["param_looped"])
	}
	for index, want := range [][]string{{"Ada"}, {}, {"Alan"}} {
		if got := names(t, looped[index]); !reflect.DeepEqual(got, want) {
			t.Errorf("itération %d = %v, attendu %v", index, got, want)
		}
	}

	entries := make(map[string]progress.Entry)
	for _, source := range tracker.Snapshot().Sources {
		entries[source.Name] = source
	}
	if sn["param_misuse"] != nil {
		t.Errorf("param hors requête : la source aurait dû échouer : %#v", sn["param_misuse"])
	}
	if entry := entries["param_misuse"]; entry.Status != progress.StatusError || !strings.Contains(entry.Error, "param") {
		t.Errorf("param hors requête : entrée = %+v", entry)
	}
}
