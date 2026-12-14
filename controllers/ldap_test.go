package controllers

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	ber "github.com/go-asn1-ber/asn1-ber"
)

// Codes de résultat et étiquettes d'opération LDAP utiles au faux annuaire.
const (
	ldapSuccess            = 0
	ldapNoSuchObject       = 32
	ldapInvalidCredentials = 49

	tagBindRequest     = 0
	tagBindResponse    = 1
	tagUnbindRequest   = 2
	tagSearchRequest   = 3
	tagSearchEntry     = 4
	tagSearchDone      = 5
	fakeDirectoryEntry = "dc=example,dc=com"
)

// fakeDirectory écoute en local et répond comme un annuaire minimal : toute
// liaison reçoit bindCode, toute recherche reçoit searchCode (précédé d'une
// entrée quand c'est un succès). Il renvoie l'hôte et le port d'écoute, et le
// nombre de liaisons reçues se lit dans binds.
func fakeDirectory(t *testing.T, bindCode, searchCode int) (host, port string, binds *atomic.Int64) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("écoute impossible : %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	count := &atomic.Int64{}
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
					switch packet.Children[1].Tag {
					case tagBindRequest:
						count.Add(1)
						conn.Write(ldapResult(id, tagBindResponse, bindCode))
					case tagSearchRequest:
						if searchCode == ldapSuccess {
							conn.Write(ldapEntry(id, fakeDirectoryEntry))
						}
						conn.Write(ldapResult(id, tagSearchDone, searchCode))
					case tagUnbindRequest:
						return
					}
				}
			}()
		}
	}()

	host, port, err = net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("adresse illisible : %v", err)
	}
	return host, port, count
}

func ldapMessage(id int64, operation *ber.Packet) []byte {
	message := ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSequence, nil, "LDAP Message")
	message.AppendChild(ber.NewInteger(ber.ClassUniversal, ber.TypePrimitive, ber.TagInteger, id, "MessageID"))
	message.AppendChild(operation)
	return message.Bytes()
}

func ldapResult(id int64, tag ber.Tag, code int) []byte {
	result := ber.Encode(ber.ClassApplication, ber.TypeConstructed, tag, nil, "Result")
	result.AppendChild(ber.NewInteger(ber.ClassUniversal, ber.TypePrimitive, ber.TagEnumerated, int64(code), "resultCode"))
	result.AppendChild(ber.NewString(ber.ClassUniversal, ber.TypePrimitive, ber.TagOctetString, "", "matchedDN"))
	result.AppendChild(ber.NewString(ber.ClassUniversal, ber.TypePrimitive, ber.TagOctetString, "", "diagnosticMessage"))
	return ldapMessage(id, result)
}

func ldapEntry(id int64, dn string) []byte {
	entry := ber.Encode(ber.ClassApplication, ber.TypeConstructed, tagSearchEntry, nil, "Search Result Entry")
	entry.AppendChild(ber.NewString(ber.ClassUniversal, ber.TypePrimitive, ber.TagOctetString, dn, "objectName"))
	entry.AppendChild(ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSequence, nil, "attributes"))
	return ldapMessage(id, entry)
}

func TestLdapConfigFromParameters(t *testing.T) {
	cfg := ldapConfigFromParameters(map[string]interface{}{
		"ldap_host":        "ldap.example.com",
		"ldap_port":        "636",
		"ldap_ssl":         "true",
		"ldap_skip_verify": "false",
		"ldap_base_dn":     "dc=example,dc=com",
		"ldap_filter":      "uid",
		"ldap_user":        "cn=reader",
		"ldap_password":    "secret",
	})
	if cfg.Host != "ldap.example.com" || cfg.Port != "636" || !cfg.SSL || cfg.SkipVerify {
		t.Fatalf("connexion mal lue : %+v", cfg)
	}
	if cfg.BaseDN != "dc=example,dc=com" || cfg.Filter != "uid" || cfg.User != "cn=reader" || cfg.Password != "secret" {
		t.Fatalf("recherche mal lue : %+v", cfg)
	}

	// Un paramètre absent ne doit pas faire paniquer la lecture.
	if empty := ldapConfigFromParameters(map[string]interface{}{}); empty != (ldapConfig{}) {
		t.Fatalf("configuration vide attendue, obtenu %+v", empty)
	}
}

func TestLdapAddress(t *testing.T) {
	for _, tc := range []struct {
		cfg  ldapConfig
		want string
	}{
		{ldapConfig{Host: "ldap.example.com", Port: "1389"}, "ldap://ldap.example.com:1389"},
		{ldapConfig{Host: "ldap.example.com"}, "ldap://ldap.example.com:389"},
		{ldapConfig{Host: "ldap.example.com", SSL: true}, "ldaps://ldap.example.com:636"},
		{ldapConfig{Host: " ldap.example.com ", SSL: true, Port: "1636"}, "ldaps://ldap.example.com:1636"},
		{ldapConfig{Host: "::1", Port: "389"}, "ldap://[::1]:389"},
	} {
		if got := tc.cfg.address(); got != tc.want {
			t.Errorf("address(%+v) = %q, attendu %q", tc.cfg, got, tc.want)
		}
	}
}

func TestLdapPortAcceptsTextAndNumber(t *testing.T) {
	for body, want := range map[string]ldapPort{
		`{"port":"389"}`:   "389",
		`{"port":" 636 "}`: "636",
		`{"port":1389}`:    "1389",
		`{}`:               "",
	} {
		var cfg ldapConfig
		if err := json.Unmarshal([]byte(body), &cfg); err != nil {
			t.Fatalf("%s : %v", body, err)
		}
		if cfg.Port != want {
			t.Errorf("%s : port %q, attendu %q", body, cfg.Port, want)
		}
	}
	var cfg ldapConfig
	if err := json.Unmarshal([]byte(`{"port":true}`), &cfg); err == nil {
		t.Fatal("un port booléen aurait dû être refusé")
	}
}

func TestLdapTestReachesTheDirectory(t *testing.T) {
	host, port, binds := fakeDirectory(t, ldapSuccess, ldapSuccess)
	probe := ldapTest(ldapConfig{
		Host: host, Port: ldapPort(port), BaseDN: fakeDirectoryEntry, User: "cn=reader", Password: "secret",
	})
	if !probe.Reachable || !probe.BaseDNFound || probe.Error != "" {
		t.Fatalf("test en succès attendu, obtenu %+v", probe)
	}
	if probe.Anonymous {
		t.Fatal("un compte de recherche était fourni")
	}
	if probe.Address != "ldap://"+net.JoinHostPort(host, port) {
		t.Fatalf("adresse inattendue : %q", probe.Address)
	}
	if binds.Load() != 1 {
		t.Fatalf("une liaison du compte de recherche attendue, %d reçues", binds.Load())
	}
}

func TestLdapTestSearchesAnonymouslyWithoutAccount(t *testing.T) {
	host, port, binds := fakeDirectory(t, ldapInvalidCredentials, ldapSuccess)
	// Un identifiant sans mot de passe ne suffit pas à se lier.
	probe := ldapTest(ldapConfig{Host: host, Port: ldapPort(port), BaseDN: fakeDirectoryEntry, User: "cn=reader"})
	if !probe.Reachable || !probe.BaseDNFound || !probe.Anonymous {
		t.Fatalf("recherche anonyme en succès attendue, obtenu %+v", probe)
	}
	if binds.Load() != 0 {
		t.Fatalf("aucune liaison attendue, %d reçues", binds.Load())
	}
}

func TestLdapTestReportsARefusedAccount(t *testing.T) {
	host, port, _ := fakeDirectory(t, ldapInvalidCredentials, ldapSuccess)
	probe := ldapTest(ldapConfig{
		Host: host, Port: ldapPort(port), BaseDN: fakeDirectoryEntry, User: "cn=reader", Password: "wrong",
	})
	if probe.Reachable || probe.BaseDNFound {
		t.Fatalf("un compte refusé ne doit pas passer pour joignable : %+v", probe)
	}
	if !strings.Contains(probe.Error, "compte de recherche refusé") {
		t.Fatalf("erreur inattendue : %q", probe.Error)
	}
	if strings.Contains(probe.Error, "wrong") {
		t.Fatalf("le mot de passe ne doit pas apparaître dans l'erreur : %q", probe.Error)
	}
}

func TestLdapTestReportsAMissingBaseDN(t *testing.T) {
	host, port, _ := fakeDirectory(t, ldapSuccess, ldapNoSuchObject)
	probe := ldapTest(ldapConfig{Host: host, Port: ldapPort(port), BaseDN: "dc=nowhere"})
	if !probe.Reachable || probe.BaseDNFound {
		t.Fatalf("annuaire joignable mais base absente attendu, obtenu %+v", probe)
	}
	if !strings.Contains(probe.Error, "base DN introuvable") {
		t.Fatalf("erreur inattendue : %q", probe.Error)
	}

	// Sans base DN, la connexion est éprouvée mais le test ne peut pas conclure.
	probe = ldapTest(ldapConfig{Host: host, Port: ldapPort(port)})
	if !probe.Reachable || probe.BaseDNFound || probe.Error == "" {
		t.Fatalf("base DN requise attendue, obtenu %+v", probe)
	}
}

func TestLdapTestReportsAnUnreachableDirectory(t *testing.T) {
	// Un port qu'on vient de libérer : plus personne n'y écoute.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("écoute impossible : %v", err)
	}
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	listener.Close()

	probe := ldapTest(ldapConfig{Host: host, Port: ldapPort(port), BaseDN: fakeDirectoryEntry})
	if probe.Reachable || !strings.Contains(probe.Error, "connexion impossible") {
		t.Fatalf("annuaire injoignable attendu, obtenu %+v", probe)
	}

	if probe := ldapTest(ldapConfig{Host: "  "}); probe.Reachable || probe.Error == "" || probe.Address != "" {
		t.Fatalf("serveur requis attendu, obtenu %+v", probe)
	}
}

func TestConnectorLdapTestHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	host, port, _ := fakeDirectory(t, ldapSuccess, ldapSuccess)

	call := func(body string) (*httptest.ResponseRecorder, ldapProbe) {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/connector/ldap/test", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		ConnectorLdapTest(c)
		var probe ldapProbe
		json.Unmarshal(recorder.Body.Bytes(), &probe)
		return recorder, probe
	}

	// Le port part en nombre, comme l'envoie un champ numérique.
	recorder, probe := call(`{"host":"` + host + `","port":` + port + `,"base_dn":"` + fakeDirectoryEntry + `"}`)
	if recorder.Code != http.StatusOK || !probe.Reachable || !probe.BaseDNFound {
		t.Fatalf("succès attendu : HTTP %d %s", recorder.Code, recorder.Body.String())
	}

	// Un échec de connexion reste une réponse 200 : c'est le résultat du test.
	recorder, probe = call(`{"host":""}`)
	if recorder.Code != http.StatusOK || probe.Reachable || probe.Error == "" {
		t.Fatalf("échec en 200 attendu : HTTP %d %s", recorder.Code, recorder.Body.String())
	}

	if recorder, _ = call(`{"host":`); recorder.Code != http.StatusBadRequest {
		t.Fatalf("requête illisible : HTTP %d, attendu 400", recorder.Code)
	}
}
