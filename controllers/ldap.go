// ldap.go — annuaire LDAP : la connexion est partagée par l'authentification
// des comptes « ldap » et par le test du connecteur.
package controllers

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-ldap/ldap/v3"
)

// ldapTimeout borne l'ouverture de la connexion puis chaque opération : un
// annuaire injoignable ne doit bloquer ni une connexion ni l'écran de test.
const ldapTimeout = 10 * time.Second

// ldapPort accepte un port écrit en chaîne ("389") comme en nombre (389) : les
// paramètres le stockent en texte, un formulaire l'envoie souvent en nombre.
type ldapPort string

func (p *ldapPort) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*p = ldapPort(strings.TrimSpace(text))
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err != nil {
		return fmt.Errorf("port illisible")
	}
	*p = ldapPort(number.String())
	return nil
}

// ldapConfig décrit l'annuaire : c'est le contenu des paramètres `ldap_*`, et
// le corps de POST /api/connector/ldap/test.
type ldapConfig struct {
	Host       string   `json:"host"`
	Port       ldapPort `json:"port"`
	SSL        bool     `json:"ssl"`
	SkipVerify bool     `json:"skip_verify"`
	BaseDN     string   `json:"base_dn"`
	Filter     string   `json:"filter"`
	User       string   `json:"user"`
	Password   string   `json:"password"`
}

// ldapProbe est le résultat d'un test : l'annuaire répond-il, le compte de
// recherche est-il accepté, la base de recherche existe-t-elle.
type ldapProbe struct {
	Reachable   bool   `json:"reachable"`
	Address     string `json:"address,omitempty"`
	Anonymous   bool   `json:"anonymous"`
	BaseDNFound bool   `json:"base_dn_found"`
	Error       string `json:"error,omitempty"`
}

// ldapConfigFromParameters lit la configuration dans les paramètres de
// l'instance. Un paramètre absent vaut sa valeur vide.
func ldapConfigFromParameters(parameters map[string]interface{}) ldapConfig {
	text := func(name string) string {
		value, _ := parameters[name].(string)
		return value
	}
	flag := func(name string) bool {
		value, _ := strconv.ParseBool(text(name))
		return value
	}
	return ldapConfig{
		Host:       text("ldap_host"),
		Port:       ldapPort(text("ldap_port")),
		SSL:        flag("ldap_ssl"),
		SkipVerify: flag("ldap_skip_verify"),
		BaseDN:     text("ldap_base_dn"),
		Filter:     text("ldap_filter"),
		User:       text("ldap_user"),
		Password:   text("ldap_password"),
	}
}

// address est l'URL de l'annuaire. Sans port, celui du protocole s'applique.
func (c ldapConfig) address() string {
	protocol, port := "ldap", "389"
	if c.SSL {
		protocol, port = "ldaps", "636"
	}
	if c.Port != "" {
		port = string(c.Port)
	}
	return fmt.Sprintf("%s://%s", protocol, net.JoinHostPort(strings.TrimSpace(c.Host), port))
}

// anonymous dit si la recherche se fait sans compte : il faut un identifiant
// et un mot de passe pour s'en servir.
func (c ldapConfig) anonymous() bool { return c.User == "" || c.Password == "" }

// ldapDial ouvre la connexion à l'annuaire, sans s'y authentifier.
func ldapDial(cfg ldapConfig) (*ldap.Conn, error) {
	conn, err := ldap.DialURL(cfg.address(),
		ldap.DialWithTLSConfig(&tls.Config{InsecureSkipVerify: cfg.SkipVerify}),
		ldap.DialWithDialer(&net.Dialer{Timeout: ldapTimeout}),
	)
	if err != nil {
		return nil, err
	}
	conn.SetTimeout(ldapTimeout)
	return conn, nil
}

// ldapBindService authentifie le compte de recherche, s'il y en a un.
func ldapBindService(conn *ldap.Conn, cfg ldapConfig) error {
	if cfg.anonymous() {
		return nil
	}
	return conn.Bind(cfg.User, cfg.Password)
}

// ldapTest éprouve une configuration sans rien enregistrer : connexion, compte
// de recherche, puis présence de la base de recherche.
func ldapTest(cfg ldapConfig) ldapProbe {
	probe := ldapProbe{Anonymous: cfg.anonymous()}
	if strings.TrimSpace(cfg.Host) == "" {
		probe.Error = "le serveur est requis"
		return probe
	}
	probe.Address = cfg.address()

	conn, err := ldapDial(cfg)
	if err != nil {
		probe.Error = fmt.Sprintf("connexion impossible : %v", err)
		return probe
	}
	defer conn.Close()

	if err := ldapBindService(conn, cfg); err != nil {
		probe.Error = fmt.Sprintf("compte de recherche refusé : %v", err)
		return probe
	}
	probe.Reachable = true

	if cfg.BaseDN == "" {
		probe.Error = "la base DN est requise"
		return probe
	}
	result, err := conn.Search(ldap.NewSearchRequest(
		cfg.BaseDN,
		ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 0, false,
		"(objectClass=*)",
		[]string{"1.1"},
		nil,
	))
	if err != nil {
		probe.Error = fmt.Sprintf("base DN introuvable : %v", err)
		return probe
	}
	if len(result.Entries) == 0 {
		probe.Error = "base DN introuvable"
		return probe
	}
	probe.BaseDNFound = true
	return probe
}

// ConnectorLdapTest vérifie que l'annuaire décrit dans la requête répond,
// sans rien enregistrer. Un échec répond 200 avec `reachable: false`.
func ConnectorLdapTest(c *gin.Context) {
	var cfg ldapConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "requête illisible"})
		return
	}
	c.JSON(http.StatusOK, ldapTest(cfg))
}
