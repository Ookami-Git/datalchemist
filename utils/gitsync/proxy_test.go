package gitsync

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"datalchemist/database"
	"datalchemist/utils/proxyconf"

	"github.com/go-git/go-git/v5/plumbing/transport"
)

var noProxy transport.ProxyOptions

// proxyRecorder joue un proxy HTTP qui note les hôtes demandés et refuse tout.
type proxyRecorder struct {
	mu    sync.Mutex
	hosts []string
	auth  []string
}

func newProxyRecorder(t *testing.T) (*proxyRecorder, *httptest.Server) {
	t.Helper()
	recorder := &proxyRecorder{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.mu.Lock()
		recorder.hosts = append(recorder.hosts, r.URL.Host)
		recorder.auth = append(recorder.auth, r.Header.Get("Proxy-Authorization"))
		recorder.mu.Unlock()
		http.Error(w, "refusé par le proxy de test", http.StatusBadGateway)
	}))
	t.Cleanup(server.Close)
	return recorder, server
}

func TestProxyForWithoutAddressKeepsDefaultTransport(t *testing.T) {
	options, err := proxyFor(Config{ProxyUsername: "alice"}, Credentials{ProxyPassword: "s3cret"})
	if err != nil || options != noProxy {
		t.Fatalf("options = %+v, err = %v", options, err)
	}
}

func TestProxyForCarriesOptionalCredentials(t *testing.T) {
	cfg := Config{Proxy: "http://proxy.lan:3128"}
	creds := Credentials{ProxyPassword: "s3cret"}

	options, err := proxyFor(cfg, creds)
	if err != nil || options.URL != "http://proxy.lan:3128" || options.Username != "" || options.Password != "" {
		t.Fatalf("sans identifiant : options = %+v, err = %v", options, err)
	}

	cfg.ProxyUsername = "alice"
	options, err = proxyFor(cfg, creds)
	if err != nil || options.Username != "alice" || options.Password != "s3cret" {
		t.Fatalf("avec identifiant : options = %+v, err = %v", options, err)
	}
}

func TestServiceTestGoesThroughConnectorProxy(t *testing.T) {
	recorder, server := newProxyRecorder(t)
	s := NewService()
	cfg := Config{URL: "http://depot.invalid/equipe/contenu.git", Proxy: server.URL, ProxyUsername: "alice"}

	if _, err := s.Test(context.Background(), cfg, CredentialsPatch{ProxyPassword: ptr("s3cret")}); err == nil {
		t.Fatal("le proxy de test refuse tout : le test de connexion aurait dû échouer")
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if len(recorder.hosts) == 0 || recorder.hosts[0] != "depot.invalid" {
		t.Fatalf("hôtes vus par le proxy = %v", recorder.hosts)
	}
	if !strings.HasPrefix(recorder.auth[0], "Basic ") {
		t.Fatalf("Proxy-Authorization = %q", recorder.auth[0])
	}
}

func TestSaveRejectsInvalidProxy(t *testing.T) {
	setupTestDatabase(t)
	s := NewService()
	for _, address := range []string{"ftp://proxy.lan", "http://alice:s3cret@proxy.lan"} {
		err := s.Save(Config{URL: "https://depot/x.git", Proxy: address}, CredentialsPatch{})
		if !errors.Is(err, proxyconf.ErrInvalid) {
			t.Fatalf("%s : err = %v", address, err)
		}
	}
	if row, _ := database.ConnectorGet(Connector); row.ID != 0 {
		t.Fatalf("configuration invalide enregistrée : %+v", row)
	}
}

func TestProxyPasswordIsStoredEncryptedAndNeverExposed(t *testing.T) {
	setupTestDatabase(t)
	s := NewService()
	cfg := Config{URL: "https://depot/x.git", Proxy: " http://proxy.lan:3128 ", ProxyUsername: " alice "}
	if err := s.Save(cfg, CredentialsPatch{ProxyPassword: ptr("proxy-s3cret")}); err != nil {
		t.Fatal(err)
	}
	settings := s.Settings()
	if !settings.HasProxyPassword || settings.Config.Proxy != "http://proxy.lan:3128" || settings.Config.ProxyUsername != "alice" {
		t.Fatalf("settings = %+v", settings)
	}
	row, _ := database.ConnectorGet(Connector)
	if strings.Contains(row.Config, "proxy-s3cret") || strings.Contains(row.Credentials, "proxy-s3cret") {
		t.Fatalf("mot de passe du proxy stocké en clair : %+v", row)
	}

	reloaded := NewService()
	if err := reloaded.Load(); err != nil {
		t.Fatal(err)
	}
	if reloaded.creds.ProxyPassword != "proxy-s3cret" {
		t.Fatal("mot de passe du proxy perdu au rechargement")
	}

	// Une chaîne vide efface le mot de passe, nil le conserve.
	if err := s.Save(cfg, CredentialsPatch{}); err != nil || !s.Settings().HasProxyPassword {
		t.Fatalf("mot de passe perdu sans modification : %v", err)
	}
	if err := s.Save(cfg, CredentialsPatch{ProxyPassword: ptr("")}); err != nil || s.Settings().HasProxyPassword {
		t.Fatalf("mot de passe non effacé : %v", err)
	}
}
