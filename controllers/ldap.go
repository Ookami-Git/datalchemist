// ldap.go — annuaire LDAP : la connexion est partagée par l'authentification
// des comptes « ldap » et par le test du connecteur.
package controllers

import (
	"crypto/tls"
	"datalchemist/database"
	"datalchemist/models"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sort"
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
	// AutoCreate crée le compte à la première connexion d'un utilisateur
	// inconnu, s'il appartient à au moins un groupe lié.
	AutoCreate bool `json:"auto_create"`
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
		AutoCreate: flag("ldap_auto_create"),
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

// ldapEntryExists dit si une entrée existe, sans rien en lire.
func ldapEntryExists(conn *ldap.Conn, dn string) error {
	result, err := conn.Search(ldap.NewSearchRequest(
		dn,
		ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 0, false,
		"(objectClass=*)",
		[]string{"1.1"},
		nil,
	))
	if err != nil {
		return err
	}
	if len(result.Entries) == 0 {
		return fmt.Errorf("aucune entrée")
	}
	return nil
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
	if err := ldapEntryExists(conn, cfg.BaseDN); err != nil {
		probe.Error = fmt.Sprintf("base DN introuvable : %v", err)
		return probe
	}
	probe.BaseDNFound = true
	return probe
}

// ---- Authentification et groupes

// ldapIdentity est ce que l'annuaire dit d'un utilisateur dont le mot de passe
// vient d'être vérifié.
type ldapIdentity struct {
	DN string
	// Name est la valeur du champ identifiant telle que l'annuaire l'écrit :
	// l'annuaire ignore la casse, pas la table des comptes.
	Name string
	// Groups liste les DN des groupes de l'utilisateur, imbriqués compris. Nil
	// quand ils n'ont pas été demandés.
	Groups []string
}

// ldapAuthenticate recherche l'utilisateur, vérifie son mot de passe en se
// liant à sa place puis, si withGroups, lit ses groupes.
func ldapAuthenticate(cfg ldapConfig, username, password string, withGroups bool) (ldapIdentity, error) {
	conn, err := ldapDial(cfg)
	if err != nil {
		return ldapIdentity{}, err
	}
	defer conn.Close()

	if err := ldapBindService(conn, cfg); err != nil {
		return ldapIdentity{}, fmt.Errorf("compte de recherche refusé : %w", err)
	}

	result, err := conn.Search(ldap.NewSearchRequest(
		cfg.BaseDN,
		ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 0, false,
		fmt.Sprintf("(&(objectClass=organizationalPerson)(%s=%s))", cfg.Filter, ldap.EscapeFilter(username)),
		[]string{cfg.Filter, "uid", "memberOf"},
		nil,
	))
	if err != nil {
		return ldapIdentity{}, err
	}
	if len(result.Entries) != 1 {
		return ldapIdentity{}, fmt.Errorf("user %s: %d entries in the directory", username, len(result.Entries))
	}
	entry := result.Entries[0]

	if err := conn.Bind(entry.DN, password); err != nil {
		return ldapIdentity{}, fmt.Errorf("failed to bind user %s", username)
	}

	identity := ldapIdentity{DN: entry.DN, Name: strings.TrimSpace(entry.GetAttributeValue(cfg.Filter))}
	if identity.Name == "" {
		identity.Name = username
	}
	if !withGroups {
		return identity, nil
	}

	// La connexion est liée à l'utilisateur, qui n'a pas forcément le droit de
	// lire les groupes : on revient au compte de recherche.
	if cfg.anonymous() {
		err = conn.UnauthenticatedBind("")
	} else {
		err = conn.Bind(cfg.User, cfg.Password)
	}
	if err != nil {
		return ldapIdentity{}, fmt.Errorf("compte de recherche refusé : %w", err)
	}

	uid := entry.GetAttributeValue("uid")
	if uid == "" {
		uid = identity.Name
	}
	identity.Groups, err = ldapGroups(conn, cfg, entry, uid)
	if err != nil {
		return ldapIdentity{}, fmt.Errorf("lecture des groupes impossible : %w", err)
	}
	return identity, nil
}

const (
	// ldapGroupDepth borne la remontée des groupes imbriqués.
	ldapGroupDepth = 10
	// ldapGroupBatch borne le nombre de groupes interrogés par recherche.
	ldapGroupBatch = 50
)

// ldapMemberClauses rend les clauses de filtre « dn est membre », pour les
// groupes groupOfNames / Active Directory (member) et groupOfUniqueNames.
func ldapMemberClauses(dn string) []string {
	escaped := ldap.EscapeFilter(dn)
	return []string{"(member=" + escaped + ")", "(uniqueMember=" + escaped + ")"}
}

// ldapGroups lit les groupes d'un utilisateur, quel que soit l'annuaire :
// l'attribut memberOf de son entrée (Active Directory, OpenLDAP avec l'overlay
// memberof), puis les groupes qui le citent comme membre (member,
// uniqueMember, memberUid des posixGroup). Les groupes imbriqués sont remontés
// niveau par niveau, de la même façon, jusqu'à ne plus rien trouver.
func ldapGroups(conn *ldap.Conn, cfg ldapConfig, entry *ldap.Entry, uid string) ([]string, error) {
	seen := map[string]bool{}
	groups := []string{}
	frontier := []string{}
	add := func(dn string) {
		key := ldapNormalizeDN(dn)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		groups = append(groups, dn)
		frontier = append(frontier, dn)
	}
	search := func(clauses []string) error {
		result, err := conn.Search(ldap.NewSearchRequest(
			cfg.BaseDN,
			ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 0, false,
			"(|"+strings.Join(clauses, "")+")",
			[]string{"memberOf"},
			nil,
		))
		if err != nil {
			return err
		}
		for _, group := range result.Entries {
			add(group.DN)
			for _, parent := range group.GetAttributeValues("memberOf") {
				add(parent)
			}
		}
		return nil
	}

	for _, dn := range entry.GetAttributeValues("memberOf") {
		add(dn)
	}
	direct := ldapMemberClauses(entry.DN)
	if uid != "" {
		direct = append(direct, "(memberUid="+ldap.EscapeFilter(uid)+")")
	}
	if err := search(direct); err != nil {
		return nil, err
	}

	for depth := 0; depth < ldapGroupDepth && len(frontier) > 0; depth++ {
		level := frontier
		frontier = nil
		for start := 0; start < len(level); start += ldapGroupBatch {
			end := min(start+ldapGroupBatch, len(level))
			clauses := []string{}
			for _, dn := range level[start:end] {
				clauses = append(clauses, ldapMemberClauses(dn)...)
			}
			if err := search(clauses); err != nil {
				return nil, err
			}
		}
	}
	return groups, nil
}

// ldapNormalizeDN rend une forme comparable d'un DN : l'annuaire ignore la
// casse et les espaces autour des séparateurs, un lien saisi à la main aussi.
func ldapNormalizeDN(dn string) string {
	parsed, err := ldap.ParseDN(dn)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(dn))
	}
	rdns := make([]string, 0, len(parsed.RDNs))
	for _, rdn := range parsed.RDNs {
		parts := make([]string, 0, len(rdn.Attributes))
		for _, attribute := range rdn.Attributes {
			parts = append(parts, strings.ToLower(strings.TrimSpace(attribute.Type))+"\x1e"+strings.ToLower(strings.TrimSpace(attribute.Value)))
		}
		sort.Strings(parts)
		rdns = append(rdns, strings.Join(parts, "\x1d"))
	}
	return strings.Join(rdns, "\x1f")
}

// ldapMatch retourne les groupes locaux accordés : un lien apparie quand le DN
// qu'il déclare figure parmi les groupes de l'utilisateur.
func ldapMatch(links []models.Group_links, groups []string) []uint {
	member := map[string]bool{}
	for _, dn := range groups {
		member[ldapNormalizeDN(dn)] = true
	}
	matched := map[uint]bool{}
	for _, link := range links {
		if key := ldapNormalizeDN(link.ExternalPath); key != "" && member[key] {
			matched[link.Gid] = true
		}
	}
	granted := make([]uint, 0, len(matched))
	for gid := range matched {
		granted = append(granted, gid)
	}
	sort.Slice(granted, func(i, j int) bool { return granted[i] < granted[j] })
	return granted
}

// ldapLogin authentifie un compte auprès de l'annuaire et aligne ses groupes
// sur les liens déclarés. known dit si le compte existe déjà : sinon il n'est
// créé que si la création automatique est active et qu'un groupe lié
// l'accueille, les liens faisant office de liste d'autorisation.
func ldapLogin(username, password string, user models.Users, known bool) (models.Users, error) {
	parameters := database.ParametersGet()
	enabledText, _ := parameters["ldap"].(string)
	if enabled, _ := strconv.ParseBool(enabledText); !enabled {
		return user, fmt.Errorf("LDAP is not enabled")
	}
	cfg := ldapConfigFromParameters(parameters)

	links, err := database.GroupLinksGet(models.LdapConnector)
	if err != nil {
		return user, err
	}
	// Sans création automatique ou sans lien, un inconnu n'a aucune chance :
	// inutile d'interroger l'annuaire.
	if !known && (!cfg.AutoCreate || len(links) == 0) {
		return user, fmt.Errorf("user %s not found", username)
	}

	identity, err := ldapAuthenticate(cfg, username, password, len(links) > 0)
	if err != nil {
		return user, err
	}
	granted := ldapMatch(links, identity.Groups)

	if !known {
		if len(granted) == 0 {
			return user, fmt.Errorf("user %s belongs to no linked LDAP group", identity.Name)
		}
		if user, err = ldapProvision(identity.Name); err != nil {
			return user, err
		}
	}

	// Sans lien, aucun groupe n'est géré par l'annuaire : rien à aligner.
	if len(links) > 0 {
		if _, _, err := database.RolesSyncFromConnector(models.LdapConnector, user.ID, granted); err != nil {
			return user, err
		}
	}
	return user, nil
}

// ldapProvision rend le compte LDAP de ce nom, en le créant s'il manque. Un
// nom déjà pris par un compte d'un autre type n'est jamais repris.
func ldapProvision(name string) (models.Users, error) {
	if existing, err := database.UserGet(name); err == nil {
		if existing.Type != models.LdapUserType {
			return existing, fmt.Errorf("user name %s is already taken by a %s account", name, existing.Type)
		}
		return existing, nil
	}
	user := models.Users{Name: name, Type: models.LdapUserType}
	user.ID = database.UserAdd(user)
	if user.ID == 0 {
		return user, fmt.Errorf("création du compte %s impossible", name)
	}
	return user, nil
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
