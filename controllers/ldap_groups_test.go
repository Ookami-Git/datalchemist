package controllers

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"datalchemist/database"
	"datalchemist/models"

	ber "github.com/go-asn1-ber/asn1-ber"
	"github.com/go-ldap/ldap/v3"
	"github.com/spf13/viper"
)

// La connexion gorm est un singleton : le premier chemin ouvert est conservé
// pour tout le package. La base est donc ouverte ici, dans un dossier qui
// survit jusqu'à la fin du package (un t.TempDir() supprimé la rendrait
// inutilisable en écriture pour les tests suivants).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "datalchemist-controllers")
	if err != nil {
		fmt.Println("create test database directory:", err)
		os.Exit(1)
	}
	viper.Set("database", filepath.Join(dir, "test.sqlite"))
	if err := database.Init(); err != nil {
		fmt.Println("initialize database:", err)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// Annuaire d'essai : des comptes, et des groupes de toutes les formes
// (memberOf façon Active Directory, member, memberUid, imbrication, cycle).
const (
	treeBase   = "dc=example,dc=com"
	treeGroups = "ou=groups,dc=example,dc=com"
	treeReader = "cn=reader,dc=example,dc=com"

	aliceDN = "uid=alice,ou=people,dc=example,dc=com"
	bobDN   = "uid=bob,ou=people,dc=example,dc=com"
	carolDN = "uid=carol,ou=people,dc=example,dc=com"

	groupAD     = "CN=AD Style,OU=Groups,DC=example,DC=com"
	groupDevs   = "cn=devs,ou=groups,dc=example,dc=com"
	groupPosix  = "cn=posix,ou=groups,dc=example,dc=com"
	groupStaff  = "cn=staff,ou=groups,dc=example,dc=com"
	groupAll    = "cn=all,ou=groups,dc=example,dc=com"
	groupOthers = "cn=others,ou=groups,dc=example,dc=com"
)

type treeEntry struct {
	dn         string
	attributes map[string][]string
}

// directoryTree est un faux annuaire qui répond selon le filtre reçu.
type directoryTree struct {
	// passwords : DN → mot de passe accepté à la liaison.
	passwords map[string]string
	// users : identifiant → entrée du compte.
	users map[string]treeEntry
	// members : DN du groupe → membres (DN, ou uid pour un posixGroup).
	members map[string][]string
	// bases : entrées dont l'existence peut être éprouvée.
	bases []string
	// groupsBroken fait échouer toute recherche de groupes.
	groupsBroken bool
}

func exampleTree() directoryTree {
	return directoryTree{
		passwords: map[string]string{
			treeReader: "reader-pw",
			aliceDN:    "alice-pw",
			bobDN:      "bob-pw",
			carolDN:    "carol-pw",
		},
		users: map[string]treeEntry{
			"alice": {aliceDN, map[string][]string{"uid": {"alice"}, "memberOf": {groupAD}}},
			"bob":   {bobDN, map[string][]string{"uid": {"bob"}}},
			"carol": {carolDN, map[string][]string{"uid": {"carol"}}},
		},
		members: map[string][]string{
			groupDevs:  {aliceDN, bobDN},
			groupPosix: {"alice"},
			groupStaff: {groupDevs, groupAll}, // staff ⊂ all ⊂ staff : un cycle
			groupAll:   {groupStaff},
			groupOthers: {
				"uid=nobody,ou=people,dc=example,dc=com",
			},
		},
		bases: []string{treeBase, treeGroups},
	}
}

func (d directoryTree) bind(name, password string) int {
	if name == "" && password == "" {
		return ldapSuccess
	}
	if expected, ok := d.passwords[name]; ok && password != "" && expected == password {
		return ldapSuccess
	}
	return ldapInvalidCredentials
}

func (d directoryTree) search(base, filter string) ([]treeEntry, int) {
	const userPrefix = "(&(objectClass=organizationalPerson)(uid="
	switch {
	case filter == "(objectClass=*)":
		for _, known := range d.bases {
			if strings.EqualFold(known, base) {
				return []treeEntry{{dn: base}}, ldapSuccess
			}
		}
		return nil, ldapNoSuchObject
	case strings.HasPrefix(filter, userPrefix):
		login := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(filter, userPrefix), "))"))
		if entry, ok := d.users[login]; ok {
			return []treeEntry{entry}, ldapSuccess
		}
		return nil, ldapSuccess
	}

	if d.groupsBroken {
		return nil, ldapNoSuchObject
	}
	found := []treeEntry{}
	for group, members := range d.members {
		for _, member := range members {
			if strings.Contains(filter, "(member="+member+")") || strings.Contains(filter, "(memberUid="+member+")") {
				found = append(found, treeEntry{dn: group})
				break
			}
		}
	}
	return found, ldapSuccess
}

// start met l'annuaire à l'écoute et renvoie son hôte et son port.
func (d directoryTree) start(t *testing.T) (string, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("écoute impossible : %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				for {
					packet, err := ber.ReadPacket(conn)
					if err != nil || len(packet.Children) < 2 {
						return
					}
					id, _ := packet.Children[0].Value.(int64)
					operation := packet.Children[1]
					switch operation.Tag {
					case tagBindRequest:
						code := d.bind(operation.Children[1].Data.String(), operation.Children[2].Data.String())
						conn.Write(ldapResult(id, tagBindResponse, code))
					case tagSearchRequest:
						filter, err := ldap.DecompileFilter(operation.Children[6])
						if err != nil {
							return
						}
						entries, code := d.search(operation.Children[0].Data.String(), filter)
						for _, entry := range entries {
							conn.Write(ldapEntryWith(id, entry))
						}
						conn.Write(ldapResult(id, tagSearchDone, code))
					case tagUnbindRequest:
						return
					}
				}
			}()
		}
	}()

	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("adresse illisible : %v", err)
	}
	return host, port
}

func ldapEntryWith(id int64, e treeEntry) []byte {
	text := func(value string) *ber.Packet {
		return ber.NewString(ber.ClassUniversal, ber.TypePrimitive, ber.TagOctetString, value, "")
	}
	entry := ber.Encode(ber.ClassApplication, ber.TypeConstructed, tagSearchEntry, nil, "Search Result Entry")
	entry.AppendChild(text(e.dn))
	attributes := ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSequence, nil, "attributes")
	for name, values := range e.attributes {
		attribute := ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSequence, nil, "attribute")
		attribute.AppendChild(text(name))
		set := ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSet, nil, "vals")
		for _, value := range values {
			set.AppendChild(text(value))
		}
		attribute.AppendChild(set)
		attributes.AppendChild(attribute)
	}
	entry.AppendChild(attributes)
	return ldapMessage(id, entry)
}

func treeConfig(host, port string) ldapConfig {
	return ldapConfig{
		Host: host, Port: ldapPort(port), BaseDN: treeBase, Filter: "uid",
		User: treeReader, Password: "reader-pw",
	}
}

func normalized(groups []string) []string {
	keys := make([]string, 0, len(groups))
	for _, dn := range groups {
		keys = append(keys, strings.ToLower(dn))
	}
	sort.Strings(keys)
	return keys
}

func TestLdapAuthenticateReadsDirectAndNestedGroups(t *testing.T) {
	host, port := exampleTree().start(t)
	cfg := treeConfig(host, port)

	// L'identifiant est rendu tel que l'annuaire l'écrit, pas tel qu'il est saisi.
	identity, err := ldapAuthenticate(cfg, "ALICE", "alice-pw", true)
	if err != nil {
		t.Fatalf("authentification : %v", err)
	}
	if identity.DN != aliceDN || identity.Name != "alice" {
		t.Fatalf("identité inattendue : %+v", identity)
	}
	// memberOf, member, memberUid, puis staff et all par imbrication ; le cycle
	// staff ↔ all ne doit ni boucler ni doublonner.
	want := normalized([]string{groupAD, groupDevs, groupPosix, groupStaff, groupAll})
	if got := normalized(identity.Groups); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("groupes lus : %v, attendu %v", got, want)
	}

	// La recherche anonyme lit les mêmes groupes.
	anonymous := cfg
	anonymous.User, anonymous.Password = "", ""
	identity, err = ldapAuthenticate(anonymous, "bob", "bob-pw", true)
	if err != nil {
		t.Fatalf("authentification anonyme : %v", err)
	}
	want = normalized([]string{groupDevs, groupStaff, groupAll})
	if got := normalized(identity.Groups); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("groupes lus en anonyme : %v, attendu %v", got, want)
	}

	// Sans lien déclaré, les groupes ne sont pas lus.
	identity, err = ldapAuthenticate(cfg, "alice", "alice-pw", false)
	if err != nil || identity.Groups != nil {
		t.Fatalf("groupes non demandés : %+v (%v)", identity, err)
	}

	for _, tc := range []struct{ user, password string }{
		{"alice", "wrong"},
		{"alice", ""},
		{"nobody", "alice-pw"},
	} {
		if _, err := ldapAuthenticate(cfg, tc.user, tc.password, true); err == nil {
			t.Fatalf("%s / %q aurait dû être refusé", tc.user, tc.password)
		}
	}

	// Une recherche des groupes en échec fait échouer la lecture plutôt que de
	// rendre un utilisateur sans groupe, qui perdrait ses appartenances.
	broken := exampleTree()
	broken.groupsBroken = true
	host, port = broken.start(t)
	if _, err := ldapAuthenticate(treeConfig(host, port), "alice", "alice-pw", true); err == nil || !strings.Contains(err.Error(), "lecture des groupes") {
		t.Fatalf("erreur de lecture des groupes attendue, obtenu %v", err)
	}
}

func TestLdapMatchComparesDistinguishedNamesLoosely(t *testing.T) {
	links := []models.Group_links{
		{Gid: 2, ExternalPath: "CN=Devs, OU=Groups, DC=Example, DC=Com"},
		{Gid: 3, ExternalPath: groupOthers},
		{Gid: 4, ExternalPath: "cn=ad style,ou=groups,dc=example,dc=com"},
		{Gid: 5, ExternalPath: "devs"},
		{Gid: 6, ExternalPath: ""},
	}
	granted := ldapMatch(links, []string{groupDevs, groupAD})
	if len(granted) != 2 || granted[0] != 2 || granted[1] != 4 {
		t.Fatalf("groupes accordés : %v, attendu [2 4]", granted)
	}
	if granted := ldapMatch(links, nil); len(granted) != 0 {
		t.Fatalf("sans groupe, rien ne doit être accordé : %v", granted)
	}
	// Un simple nom ne vaut pas un DN : cn=devs d'une autre branche ne passe pas.
	if granted := ldapMatch(links, []string{"cn=devs,ou=elsewhere,dc=example,dc=com"}); len(granted) != 0 {
		t.Fatalf("un groupe homonyme d'une autre branche a été accordé : %v", granted)
	}
}

// ldapDatabase prépare une base vide branchée sur l'annuaire d'essai.
func ldapDatabase(t *testing.T, host, port string, autoCreate bool) {
	t.Helper()
	db, err := database.OpenGorm()
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"DELETE FROM users", "DELETE FROM roles", "DELETE FROM group_links", "DELETE FROM groups WHERE id <> 1",
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatalf("%s : %v", statement, err)
		}
	}
	for name, value := range map[string]string{
		"ldap": "true", "ldap_host": host, "ldap_port": port, "ldap_ssl": "false",
		"ldap_base_dn": treeBase, "ldap_filter": "uid", "ldap_user": treeReader, "ldap_password": "reader-pw",
		"ldap_auto_create": map[bool]string{true: "true", false: "false"}[autoCreate],
	} {
		database.ParametersUpdate(models.Parameters{Name: name, Value: value})
	}
}

func rolesOf(t *testing.T, uid uint) []int {
	t.Helper()
	roles, err := database.RolesByUsers()
	if err != nil {
		t.Fatal(err)
	}
	groups := append([]int{}, roles[int(uid)]...)
	sort.Ints(groups)
	return groups
}

func linkLdapGroup(t *testing.T, name, dn string) uint {
	t.Helper()
	gid := database.GroupAdd(models.Groups{Name: name})
	if gid == 0 {
		t.Fatalf("create group %s", name)
	}
	if _, err := database.GroupLinkAdd(models.Group_links{Connector: models.LdapConnector, Gid: gid, ExternalPath: dn}); err != nil {
		t.Fatalf("link group %s: %v", name, err)
	}
	return gid
}

func TestLoginCheckSyncsLdapGroupsOnLogin(t *testing.T) {
	host, port := exampleTree().start(t)
	ldapDatabase(t, host, port, false)

	uid := database.UserAdd(models.Users{Name: "alice", Type: models.LdapUserType})
	if uid == 0 {
		t.Fatal("create ldap user")
	}

	// Sans lien, la connexion ne touche à aucune appartenance.
	manual := database.GroupAdd(models.Groups{Name: "manual"})
	database.RolesAdd(models.Roles{Gid: manual, User: uid})
	if _, err := LoginCheck("alice", "alice-pw"); err != nil {
		t.Fatalf("connexion sans lien : %v", err)
	}
	if got := rolesOf(t, uid); len(got) != 1 || got[0] != int(manual) {
		t.Fatalf("appartenances sans lien : %v", got)
	}

	nested := linkLdapGroup(t, "everyone", strings.ToUpper(groupAll)) // accordé par imbrication
	stale := linkLdapGroup(t, "others", groupOthers)                  // alice n'en est pas
	database.RolesAdd(models.Roles{Gid: stale, User: uid})

	if _, err := LoginCheck("alice", "alice-pw"); err != nil {
		t.Fatalf("connexion : %v", err)
	}
	got := rolesOf(t, uid)
	want := []int{int(manual), int(nested)}
	sort.Ints(want)
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("appartenances après synchro : %v, attendu %v", got, want)
	}

	if _, err := LoginCheck("alice", "wrong"); err == nil {
		t.Fatal("un mauvais mot de passe doit être refusé")
	}

	// Annuaire désactivé : plus de connexion, appartenances intactes.
	database.ParametersUpdate(models.Parameters{Name: "ldap", Value: "false"})
	if _, err := LoginCheck("alice", "alice-pw"); err == nil {
		t.Fatal("un annuaire désactivé ne doit plus connecter personne")
	}
	if got := rolesOf(t, uid); len(got) != 2 {
		t.Fatalf("appartenances modifiées par un refus : %v", got)
	}
}

func TestLoginCheckCreatesLdapAccountOnlyWhenAllowed(t *testing.T) {
	host, port := exampleTree().start(t)
	ldapDatabase(t, host, port, false)
	devs := linkLdapGroup(t, "developers", groupDevs)

	// Création automatique inactive : un inconnu reste dehors.
	if _, err := LoginCheck("bob", "bob-pw"); err == nil {
		t.Fatal("sans création automatique, un inconnu ne doit pas entrer")
	}
	if _, err := database.UserGet("bob"); err == nil {
		t.Fatal("un compte a été créé sans création automatique")
	}

	database.ParametersUpdate(models.Parameters{Name: "ldap_auto_create", Value: "true"})

	// carol existe dans l'annuaire mais n'appartient à aucun groupe lié.
	if _, err := LoginCheck("carol", "carol-pw"); err == nil {
		t.Fatal("hors de tout groupe lié, aucun compte ne doit être créé")
	}
	if _, err := database.UserGet("carol"); err == nil {
		t.Fatal("un compte a été créé hors de tout groupe lié")
	}
	if _, err := LoginCheck("bob", "wrong"); err == nil {
		t.Fatal("un mauvais mot de passe ne doit créer aucun compte")
	}
	if _, err := database.UserGet("bob"); err == nil {
		t.Fatal("un compte a été créé avec un mauvais mot de passe")
	}

	// Saisi en majuscules, le compte prend le nom que l'annuaire lui donne.
	if _, err := LoginCheck("BOB", "bob-pw"); err != nil {
		t.Fatalf("première connexion : %v", err)
	}
	bob, err := database.UserGet("bob")
	if err != nil || bob.Type != models.LdapUserType {
		t.Fatalf("compte créé inattendu : %+v (%v)", bob, err)
	}
	if got := rolesOf(t, bob.ID); len(got) != 1 || got[0] != int(devs) {
		t.Fatalf("appartenances du nouveau compte : %v", got)
	}
	// Une seconde connexion, sous une autre casse, ne crée pas de doublon.
	if _, err := LoginCheck("Bob", "bob-pw"); err != nil {
		t.Fatalf("seconde connexion : %v", err)
	}
	if _, err := database.UserGet("Bob"); err == nil {
		t.Fatal("un doublon a été créé pour une autre casse")
	}

	// Un nom déjà pris par un compte local n'est pas repris par l'annuaire.
	if id := database.UserAdd(models.Users{Name: "alice", Type: "local", Password: "x"}); id == 0 {
		t.Fatal("create local user")
	}
	if _, err := LoginCheck("ALICE", "alice-pw"); err == nil {
		t.Fatal("un compte local homonyme ne doit pas être repris par l'annuaire")
	}
	if alice, _ := database.UserGet("alice"); alice.Type != "local" {
		t.Fatalf("le compte local a changé de type : %+v", alice)
	}

	// Sans aucun lien, la création automatique n'ouvre rien.
	db, _ := database.OpenGorm()
	db.Exec("DELETE FROM group_links")
	db.Exec("DELETE FROM users WHERE name = 'bob'")
	if _, err := LoginCheck("bob", "bob-pw"); err == nil {
		t.Fatal("sans lien, aucun compte ne doit être créé")
	}
}
