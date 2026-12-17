package utils

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"datalchemist/utils/progress"
)

func rulesFromJSON(t *testing.T, definition string) getRuleSet {
	t.Helper()
	var daSource map[string]interface{}
	if err := json.Unmarshal([]byte(definition), &daSource); err != nil {
		t.Fatalf("définition de test invalide : %v", err)
	}
	set, err := parseGetRules(daSource)
	if err != nil {
		t.Fatalf("parseGetRules: %v", err)
	}
	return set
}

// Sans règle, la source n'a rien demandé : rien n'est contrôlé.
func TestParseGetRulesIsOptional(t *testing.T) {
	if set := rulesFromJSON(t, `{"src":"text"}`); set.active() {
		t.Fatalf("une source sans règle ne doit rien contrôler : %+v", set)
	}
	if set := rulesFromJSON(t, `{"getRules":null}`); set.active() {
		t.Fatalf("getRules null ne doit rien contrôler : %+v", set)
	}
	if set := rulesFromJSON(t, `{"getStrict":true}`); !set.active() {
		t.Fatal("getStrict seul doit activer le contrôle")
	}
	// Le type par défaut est une chaîne.
	if set := rulesFromJSON(t, `{"getRules":{"nom":{}}}`); set.Rules["nom"].Type != getTypeString {
		t.Fatalf("type par défaut = %q", set.Rules["nom"].Type)
	}
}

// Une règle mal écrite ne doit pas être ignorée : la variable passerait sans
// contrôle alors que l'auteur la croit protégée.
func TestParseGetRulesRejectsInvalidRules(t *testing.T) {
	invalid := map[string]string{
		"type inconnu":         `{"getRules":{"x":{"type":"uuid"}}}`,
		"motif invalide":       `{"getRules":{"x":{"pattern":"("}}}`,
		"enum sans valeurs":    `{"getRules":{"x":{"type":"enum"}}}`,
		"règle nulle":          `{"getRules":{"x":null}}`,
		"forme inattendue":     `{"getRules":["x"]}`,
		"contrainte mal typée": `{"getRules":{"x":{"type":"int","min":"un"}}}`,
	}
	for name, definition := range invalid {
		var daSource map[string]interface{}
		if err := json.Unmarshal([]byte(definition), &daSource); err != nil {
			t.Fatalf("%s : définition de test invalide : %v", name, err)
		}
		if _, err := parseGetRules(daSource); err == nil {
			t.Errorf("%s : une erreur était attendue", name)
		}
	}
}

func TestApplyGetRulesValidatesValues(t *testing.T) {
	set := rulesFromJSON(t, `{"getRules":{
		"page":   {"type":"int","min":1,"max":100},
		"ratio":  {"type":"number","min":0,"max":1},
		"actif":  {"type":"bool"},
		"tri":    {"type":"enum","values":["nom","date"]},
		"client": {"type":"string","minLength":2,"maxLength":5,"pattern":"[a-zé]+"}
	}}`)

	accepted := []struct{ name, value, want string }{
		{"page", "7", "7"},
		{"page", "007", "7"}, // forme canonique réécrite par le serveur
		{"page", "+5", "5"},
		{"ratio", "0.50", "0.5"},
		{"ratio", "1e-1", "0.1"},
		{"actif", "true", "true"},
		{"actif", "0", "0"},
		{"tri", "date", "date"},
		{"client", "acme", "acme"},
		{"client", "éééée", "éééée"}, // 5 caractères, 10 octets
	}
	for _, c := range accepted {
		got, err := applyGetRules(url.Values{c.name: {c.value}}, set)
		if err != nil {
			t.Errorf("get.%s=%q refusé : %v", c.name, c.value, err)
			continue
		}
		if got.Get(c.name) != c.want {
			t.Errorf("get.%s=%q → %q, attendu %q", c.name, c.value, got.Get(c.name), c.want)
		}
	}

	rejected := []struct{ name, value string }{
		{"page", "1 OR 1=1"},
		{"page", "1; DROP TABLE users"},
		{"page", "1.5"},
		{"page", "0"},   // sous le minimum
		{"page", "101"}, // au-dessus du maximum
		{"page", "99999999999999999999"},
		{"ratio", "NaN"},
		{"ratio", "Inf"},
		{"ratio", "2"},
		{"ratio", "0.5; --"},
		{"actif", "yes"},
		{"actif", "1 OR 1"},
		{"tri", "nom; DROP TABLE users"},
		{"tri", "NOM"},
		{"client", "a"},      // trop court
		{"client", "abcdef"}, // trop long
		{"client", "ab'--"},  // hors motif
		{"client", "ab\nc"},  // le motif couvre toute la valeur
		{"client", "abc' OR '1'='1"},
	}
	for _, c := range rejected {
		if _, err := applyGetRules(url.Values{c.name: {c.value}}, set); err == nil {
			t.Errorf("get.%s=%q aurait dû être refusé", c.name, c.value)
		} else if !strings.HasPrefix(err.Error(), "get."+c.name+":") {
			t.Errorf("get.%s=%q : l'erreur doit nommer la variable : %v", c.name, c.value, err)
		}
	}
}

// Un motif non ancré par l'auteur couvre quand même toute la valeur.
func TestApplyGetRulesAnchorsPattern(t *testing.T) {
	set := rulesFromJSON(t, `{"getRules":{"id":{"pattern":"[0-9]+|all"}}}`)
	for _, value := range []string{"42", "all"} {
		if _, err := applyGetRules(url.Values{"id": {value}}, set); err != nil {
			t.Errorf("%q refusé : %v", value, err)
		}
	}
	for _, value := range []string{"42 OR 1=1", "x42", "all'", "tall"} {
		if _, err := applyGetRules(url.Values{"id": {value}}, set); err == nil {
			t.Errorf("%q aurait dû être refusé", value)
		}
	}
}

func TestApplyGetRulesRequiredAndMultipleValues(t *testing.T) {
	set := rulesFromJSON(t, `{"getRules":{"id":{"type":"int","required":true},"page":{"type":"int"}}}`)

	if _, err := applyGetRules(url.Values{}, set); err == nil {
		t.Error("une variable obligatoire absente doit être refusée")
	}
	// `?id=` : l'éditeur envoie une valeur vide pour une variable non renseignée.
	if _, err := applyGetRules(url.Values{"id": {""}}, set); err == nil {
		t.Error("une variable obligatoire vide doit être refusée")
	}
	// Une variable facultative absente ou vide n'est pas contrôlée.
	got, err := applyGetRules(url.Values{"id": {"1"}, "page": {""}}, set)
	if err != nil {
		t.Fatalf("variable facultative vide refusée : %v", err)
	}
	if values, present := got["page"]; !present || len(values) != 1 || values[0] != "" {
		t.Errorf("la variable facultative vide doit rester telle quelle : %#v", got)
	}
	// `?id=1&id=2` : le gabarit ne lirait que la première, la seconde passerait
	// sans contrôle.
	if _, err := applyGetRules(url.Values{"id": {"1", "2"}}, set); err == nil {
		t.Error("plusieurs valeurs pour une variable déclarée doivent être refusées")
	}
}

// Hors mode strict, une variable non déclarée passe comme avant ; en mode
// strict elle disparaît. Dans les deux cas l'entrée, partagée entre les
// sources, n'est pas modifiée.
func TestApplyGetRulesUndeclaredVariables(t *testing.T) {
	input := url.Values{"page": {"007"}, "libre": {"a'b", "c"}}

	permissive, err := applyGetRules(input, rulesFromJSON(t, `{"getRules":{"page":{"type":"int"}}}`))
	if err != nil {
		t.Fatalf("permissif : %v", err)
	}
	if len(permissive["libre"]) != 2 || permissive["libre"][0] != "a'b" {
		t.Errorf("la variable non déclarée doit passer telle quelle : %#v", permissive)
	}

	strict, err := applyGetRules(input, rulesFromJSON(t, `{"getStrict":true,"getRules":{"page":{"type":"int"}}}`))
	if err != nil {
		t.Fatalf("strict : %v", err)
	}
	if _, present := strict["libre"]; present || strict.Get("page") != "7" {
		t.Errorf("le mode strict ne garde que les variables déclarées : %#v", strict)
	}

	if input.Get("page") != "007" || len(input["libre"]) != 2 {
		t.Errorf("l'entrée a été modifiée : %#v", input)
	}
}

// Le contexte `get` n'est pas toujours un url.Values (appelants internes).
func TestApplyGetRulesAcceptsOtherShapes(t *testing.T) {
	set := rulesFromJSON(t, `{"getRules":{"page":{"type":"int","required":true}}}`)
	shapes := []interface{}{
		map[string][]string{"page": {"3"}},
		map[string]interface{}{"page": "3"},
		map[string]interface{}{"page": []interface{}{"3"}},
		map[string]interface{}{"page": []string{"3"}},
	}
	for _, shape := range shapes {
		got, err := applyGetRules(shape, set)
		if err != nil || got.Get("page") != "3" {
			t.Errorf("%#v → %#v, %v", shape, got, err)
		}
	}
	if _, err := applyGetRules(nil, set); err == nil {
		t.Error("sans paramètres, la variable obligatoire manque")
	}
}

// De bout en bout : la source reçoit la valeur validée, échoue sur une valeur
// invalide, et une source voisine sans règle garde les paramètres d'origine.
func TestRunPlanAppliesGetRules(t *testing.T) {
	setupTestDatabase(t)

	guardedID := createSource(t, "getrules_guarded",
		`{"src":"text","type":"text","query":"page={{ get.page[0] }} libre={{ 'oui' if get.libre else 'non' }}","getRules":{"page":{"type":"int","min":1}},"getStrict":true}`)
	freeID := createSource(t, "getrules_free",
		`{"src":"text","type":"text","query":"page={{ get.page[0] }} libre={{ 'oui' if get.libre else 'non' }}"}`)
	brokenID := createSource(t, "getrules_broken",
		`{"src":"text","type":"text","query":"x","getRules":{"page":{"type":"uuid"}}}`)
	itemID := createItem(t, "getrules_item", guardedID, freeID, brokenID)

	run := func(get url.Values) (map[string]interface{}, map[string]progress.Entry) {
		plan, err := PlanForItem(fmt.Sprint(itemID))
		if err != nil {
			t.Fatalf("plan item: %v", err)
		}
		tracker := progress.New()
		data := newTestData()
		data["get"] = get
		RunPlan(plan, &data, tracker, nil)
		entries := make(map[string]progress.Entry)
		for _, source := range tracker.Snapshot().Sources {
			entries[source.Name] = source
		}
		// La validation d'une source ne doit pas toucher aux paramètres du plan.
		if got := data["get"].(url.Values); got.Get("page") != get.Get("page") || got.Get("libre") != get.Get("libre") {
			t.Errorf("les paramètres du plan ont été modifiés : %#v", got)
		}
		return data["sn"].(map[string]interface{}), entries
	}

	sn, entries := run(url.Values{"page": {"007"}, "libre": {"x"}})
	if sn["getrules_guarded"] != "page=7 libre=non" {
		t.Errorf("source contrôlée = %#v", sn["getrules_guarded"])
	}
	if sn["getrules_free"] != "page=007 libre=oui" {
		t.Errorf("source libre = %#v", sn["getrules_free"])
	}
	if entry := entries["getrules_broken"]; entry.Status != progress.StatusError || !strings.Contains(entry.Error, "getRules.page") {
		t.Errorf("règle invalide : entrée = %+v", entry)
	}

	sn, entries = run(url.Values{"page": {"1 OR 1=1"}, "libre": {"x"}})
	if sn["getrules_guarded"] != nil {
		t.Errorf("la source contrôlée aurait dû échouer : %#v", sn["getrules_guarded"])
	}
	if entry := entries["getrules_guarded"]; entry.Status != progress.StatusError || !strings.Contains(entry.Error, "get.page") {
		t.Errorf("valeur invalide : entrée = %+v", entry)
	}
	if sn["getrules_free"] != "page=1 OR 1=1 libre=oui" {
		t.Errorf("la source sans règle ne doit pas être affectée : %#v", sn["getrules_free"])
	}
}
