package utils

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nikolalohinski/gonja/v2"
	"github.com/nikolalohinski/gonja/v2/exec"
)

// Le filtre `param` lie une valeur à la requête d'une source base de données :
// le gabarit reçoit un marqueur (`?` ou `$1`), et la valeur part à part, comme
// argument de la requête. Elle ne peut alors plus être lue comme du SQL, quoi
// qu'elle contienne.
//
//	SELECT * FROM clients WHERE nom = {{ get.nom[0] | param }}
//
// Son usage est facultatif : une requête qui insère ses variables directement
// reste exécutée telle quelle.

const (
	// sqlParamsKey est la clé du contexte de rendu où le filtre trouve le
	// collecteur d'arguments de la source en cours.
	sqlParamsKey = "__sql_params"
	// sqlArgsKey porte les arguments liés dans la définition rendue, jusqu'à
	// GetSourceContent.
	sqlArgsKey = "__sql_args"
)

var errParamOutsideQuery = errors.New("param: only available in the query of a database source")

// sqlParams collecte les arguments liés pendant le rendu d'une source. Il
// n'est actif que le temps de rendre la requête d'une base de données : partout
// ailleurs (URL, chemin, en-tête), `param` n'a pas de sens et est refusé.
type sqlParams struct {
	dbtype  string
	active  bool
	misused bool
	args    []interface{}
}

// add enregistre un argument et retourne son marqueur dans la requête.
func (params *sqlParams) add(value interface{}) string {
	params.args = append(params.args, value)
	if params.dbtype == "postgres" {
		return "$" + strconv.Itoa(len(params.args))
	}
	return "?"
}

// bindable indique si une valeur peut être un argument de requête : un
// scalaire. Une structure (objet d'une source, par exemple) n'a pas de
// représentation SQL.
func bindable(value interface{}) bool {
	if value == nil {
		return true
	}
	if _, ok := value.(time.Time); ok {
		return true
	}
	switch reflect.ValueOf(value).Kind() {
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	}
	return false
}

// paramFilter est le filtre gonja `param`. Une liste produit un marqueur par
// élément (`?, ?, ?`), pour un `IN (...)`.
var paramFilter exec.FilterFunction = func(e *exec.Evaluator, in *exec.Value, params *exec.VarArgs) *exec.Value {
	if in.IsError() {
		return in
	}
	if err := params.Take(); err != nil {
		return exec.AsValue(exec.ErrInvalidCall(err))
	}

	raw, _ := e.Environment.Context.Get(sqlParamsKey)
	collector, ok := raw.(*sqlParams)
	if !ok {
		return exec.AsValue(errParamOutsideQuery)
	}
	if !collector.active {
		collector.misused = true
		return exec.AsValue(errParamOutsideQuery)
	}

	if in.IsList() {
		var values []interface{}
		in.Iterate(func(_, _ int, key, _ *exec.Value) bool {
			values = append(values, key.Interface())
			return true
		}, func() {})
		if len(values) == 0 {
			return exec.AsValue(errors.New("param: empty list"))
		}
		markers := make([]string, len(values))
		for index, value := range values {
			if !bindable(value) {
				return exec.AsValue(fmt.Errorf("param: list item %d is not a scalar value", index))
			}
			markers[index] = collector.add(value)
		}
		return exec.AsSafeValue(strings.Join(markers, ", "))
	}

	value := in.Interface()
	if !bindable(value) {
		return exec.AsValue(errors.New("param: not a scalar value"))
	}
	return exec.AsSafeValue(collector.add(value))
}

var registerFiltersOnce sync.Once

// registerFilters déclare les filtres propres à Datalchemist auprès de gonja.
func registerFilters() {
	registerFiltersOnce.Do(func() {
		gonja.DefaultEnvironment.Filters.Register("secret", secretFilter)
		gonja.DefaultEnvironment.Filters.Register("param", paramFilter)
	})
}

// renderTemplate rend un gabarit et retourne l'erreur éventuelle, là où Render
// la remplace par un texte.
func renderTemplate(template string, data map[string]interface{}) (string, error) {
	registerFilters()

	tpl, err := gonja.FromString(template)
	if err != nil {
		return "", err
	}
	var output strings.Builder
	if err := tpl.Execute(&output, exec.NewContext(data)); err != nil {
		return "", err
	}
	return output.String(), nil
}

func isDatabaseType(value interface{}) bool {
	switch value {
	case "sqlite", "postgres", "mysql":
		return true
	}
	return false
}

// renderSource rend les gabarits d'une définition de source. La requête d'une
// base de données est rendue à part, avec le collecteur d'arguments actif : ses
// valeurs liées sont jointes à la définition rendue sous sqlArgsKey.
//
// Les règles GET ne sont pas des gabarits : elles sont écartées du rendu.
func renderSource(daSource map[string]interface{}, data map[string]interface{}) (map[string]interface{}, error) {
	collector := &sqlParams{}
	context := make(map[string]interface{}, len(data)+1)
	for key, value := range data {
		context[key] = value
	}
	context[sqlParamsKey] = collector

	definition := make(map[string]interface{}, len(daSource))
	for key, value := range daSource {
		switch key {
		case "query", sourceKeyGetRules, sourceKeyGetStrict, sqlArgsKey:
			continue
		}
		definition[key] = value
	}

	rendered, ok := RenderAllStrings(definition, context).(map[string]interface{})
	if !ok {
		return nil, errors.New("source: invalid definition")
	}

	// Le type peut lui-même être un gabarit : il n'est connu qu'une fois rendu.
	switch query := daSource["query"].(type) {
	case string:
		if isDatabaseType(rendered["type"]) {
			collector.dbtype = rendered["type"].(string)
			collector.active = true
			text, err := renderTemplate(query, context)
			collector.active = false
			if err != nil {
				return nil, fmt.Errorf("query: %w", err)
			}
			rendered["query"] = text
			if len(collector.args) > 0 {
				rendered[sqlArgsKey] = collector.args
			}
		} else {
			rendered["query"] = Render(query, &context)
		}
	case nil:
	default:
		rendered["query"] = query
	}

	if collector.misused {
		return nil, errParamOutsideQuery
	}
	return rendered, nil
}
