package utils

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"unicode/utf8"
)

// Les règles GET d'une source (`getRules`) sont facultatives : une source qui
// n'en déclare pas reçoit les paramètres d'URL tels quels, comme avant leur
// introduction. Quand elles existent, elles sont appliquées avant le rendu des
// gabarits de la source : une valeur qui ne les respecte pas fait échouer la
// source, au lieu d'atteindre une requête SQL, une URL ou un chemin de fichier.

// Clés de la définition de source portant les règles.
const (
	sourceKeyGetRules  = "getRules"
	sourceKeyGetStrict = "getStrict"
)

// Types de variable acceptés par une règle.
const (
	getTypeString = "string"
	getTypeInt    = "int"
	getTypeNumber = "number"
	getTypeBool   = "bool"
	getTypeEnum   = "enum"
)

// getRule contraint une variable GET.
type getRule struct {
	Type      string   `json:"type"`
	Required  bool     `json:"required"`
	Min       *float64 `json:"min"`
	Max       *float64 `json:"max"`
	MinLength *int     `json:"minLength"`
	MaxLength *int     `json:"maxLength"`
	Pattern   string   `json:"pattern"`
	Values    []string `json:"values"`

	pattern *regexp.Regexp
}

// getRuleSet regroupe les règles d'une source. Strict retire de `get` toute
// variable non déclarée (liste blanche) ; sinon elle passe telle quelle.
type getRuleSet struct {
	Rules  map[string]*getRule
	Strict bool
}

// active indique si la source a demandé un contrôle de ses variables GET.
func (set getRuleSet) active() bool {
	return len(set.Rules) > 0 || set.Strict
}

// parseGetRules lit les règles d'une définition de source. Une règle mal
// formée est une erreur : l'ignorer laisserait passer sans contrôle une
// variable que l'auteur croit protégée.
func parseGetRules(daSource map[string]interface{}) (getRuleSet, error) {
	set := getRuleSet{}
	if strict, ok := daSource[sourceKeyGetStrict].(bool); ok {
		set.Strict = strict
	}

	raw, present := daSource[sourceKeyGetRules]
	if !present || raw == nil {
		return set, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return set, fmt.Errorf("%s: %w", sourceKeyGetRules, err)
	}
	if err := json.Unmarshal(encoded, &set.Rules); err != nil {
		return set, fmt.Errorf("%s: %w", sourceKeyGetRules, err)
	}

	for name, rule := range set.Rules {
		if rule == nil {
			return set, fmt.Errorf("%s.%s: empty rule", sourceKeyGetRules, name)
		}
		if rule.Type == "" {
			rule.Type = getTypeString
		}
		switch rule.Type {
		case getTypeString, getTypeInt, getTypeNumber, getTypeBool:
		case getTypeEnum:
			if len(rule.Values) == 0 {
				return set, fmt.Errorf("%s.%s: enum without values", sourceKeyGetRules, name)
			}
		default:
			return set, fmt.Errorf("%s.%s: unknown type %q", sourceKeyGetRules, name, rule.Type)
		}
		if rule.Pattern != "" {
			// Le motif doit couvrir toute la valeur : sans ancrage, `[a-z]+`
			// accepterait `a'; DROP TABLE x`.
			compiled, err := regexp.Compile(`^(?:` + rule.Pattern + `)$`)
			if err != nil {
				return set, fmt.Errorf("%s.%s: invalid pattern: %w", sourceKeyGetRules, name, err)
			}
			rule.pattern = compiled
		}
	}
	return set, nil
}

// getValues ramène la valeur `get` du contexte à la forme des paramètres
// d'URL. Les handlers fournissent un url.Values ; les autres formes viennent
// d'appelants internes ou de tests.
func getValues(get interface{}) url.Values {
	values := url.Values{}
	switch typed := get.(type) {
	case url.Values:
		for name, list := range typed {
			values[name] = append([]string(nil), list...)
		}
	case map[string][]string:
		for name, list := range typed {
			values[name] = append([]string(nil), list...)
		}
	case map[string]interface{}:
		for name, value := range typed {
			switch list := value.(type) {
			case []string:
				values[name] = append([]string(nil), list...)
			case []interface{}:
				for _, entry := range list {
					values[name] = append(values[name], fmt.Sprint(entry))
				}
			case nil:
			default:
				values[name] = []string{fmt.Sprint(list)}
			}
		}
	}
	return values
}

// applyGetRules valide les paramètres d'URL contre les règles d'une source et
// retourne ceux que la source a le droit de voir. L'entrée n'est pas modifiée :
// elle est partagée avec les autres sources du plan.
//
// Une valeur vide vaut absence : l'éditeur envoie `?x=` pour une variable sans
// valeur d'aperçu.
func applyGetRules(get interface{}, set getRuleSet) (url.Values, error) {
	values := getValues(get)

	names := make([]string, 0, len(set.Rules))
	for name := range set.Rules {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		rule := set.Rules[name]
		received := values[name]
		if len(received) > 1 {
			return nil, fmt.Errorf("get.%s: a single value is expected", name)
		}
		if len(received) == 0 || received[0] == "" {
			if rule.Required {
				return nil, fmt.Errorf("get.%s: required", name)
			}
			continue
		}
		checked, err := rule.check(received[0])
		if err != nil {
			return nil, fmt.Errorf("get.%s: %w", name, err)
		}
		values[name] = []string{checked}
	}

	if set.Strict {
		for name := range values {
			if _, declared := set.Rules[name]; !declared {
				delete(values, name)
			}
		}
	}
	return values, nil
}

// check valide une valeur et la retourne sous sa forme canonique : un nombre
// accepté est réécrit par le serveur, il ne reste rien de la saisie d'origine.
func (rule *getRule) check(value string) (string, error) {
	switch rule.Type {
	case getTypeInt:
		number, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return "", fmt.Errorf("expected an integer")
		}
		if err := rule.checkRange(float64(number)); err != nil {
			return "", err
		}
		return strconv.FormatInt(number, 10), nil

	case getTypeNumber:
		number, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return "", fmt.Errorf("expected a number")
		}
		if err := rule.checkRange(number); err != nil {
			return "", err
		}
		return strconv.FormatFloat(number, 'f', -1, 64), nil

	case getTypeBool:
		switch value {
		case "true", "false", "1", "0":
			return value, nil
		}
		return "", fmt.Errorf("expected true, false, 1 or 0")

	case getTypeEnum:
		for _, allowed := range rule.Values {
			if value == allowed {
				return value, nil
			}
		}
		return "", fmt.Errorf("value not allowed")
	}

	// string
	length := utf8.RuneCountInString(value)
	if rule.MinLength != nil && length < *rule.MinLength {
		return "", fmt.Errorf("shorter than %d characters", *rule.MinLength)
	}
	if rule.MaxLength != nil && length > *rule.MaxLength {
		return "", fmt.Errorf("longer than %d characters", *rule.MaxLength)
	}
	if rule.pattern != nil && !rule.pattern.MatchString(value) {
		return "", fmt.Errorf("does not match the expected pattern")
	}
	return value, nil
}

func (rule *getRule) checkRange(number float64) error {
	if rule.Min != nil && number < *rule.Min {
		return fmt.Errorf("lower than %s", strconv.FormatFloat(*rule.Min, 'f', -1, 64))
	}
	if rule.Max != nil && number > *rule.Max {
		return fmt.Errorf("greater than %s", strconv.FormatFloat(*rule.Max, 'f', -1, 64))
	}
	return nil
}
