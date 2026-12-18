package gitlabauth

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
)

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

func TestTestGoesThroughConnectorProxy(t *testing.T) {
	setupTestDatabase(t)
	recorder, server := newProxyRecorder(t)
	service := NewService()

	cfg := Config{URL: "http://gitlab.invalid", Proxy: server.URL, ProxyUsername: "alice"}
	probe, err := service.Test(context.Background(), cfg, CredentialsPatch{ProxyPassword: stringPtr("s3cret")})
	if err != nil || probe.Reachable || !strings.Contains(probe.Error, "502") {
		t.Fatalf("probe = %+v, err = %v", probe, err)
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if len(recorder.hosts) != 1 || recorder.hosts[0] != "gitlab.invalid" {
		t.Fatalf("hôtes vus par le proxy = %v", recorder.hosts)
	}
	if !strings.HasPrefix(recorder.auth[0], "Basic ") {
		t.Fatalf("Proxy-Authorization = %q", recorder.auth[0])
	}
}

func TestAuthenticateGoesThroughConnectorProxy(t *testing.T) {
	setupTestDatabase(t)
	stub := newGitlabStub(t)
	recorder, server := newProxyRecorder(t)
	service := configuredService(t, stub, Config{Proxy: server.URL})

	if _, err := service.Authenticate(context.Background(), stub.code, "verifier", "http://datalchemist/callback"); err == nil {
		t.Fatal("le proxy de test refuse tout : l'authentification aurait dû échouer")
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if len(recorder.hosts) == 0 || recorder.hosts[0] != strings.TrimPrefix(stub.server.URL, "http://") {
		t.Fatalf("hôtes vus par le proxy = %v", recorder.hosts)
	}
	if recorder.auth[0] != "" {
		t.Fatalf("identifiants envoyés sans identifiant configuré : %q", recorder.auth[0])
	}
}

func TestSaveRejectsInvalidProxy(t *testing.T) {
	setupTestDatabase(t)
	service := NewService()
	for _, address := range []string{"ftp://proxy.lan", "http://alice:s3cret@proxy.lan"} {
		err := service.Save(Config{URL: "https://gitlab.lan", ClientID: "id", Proxy: address}, CredentialsPatch{})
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
	service := NewService()
	cfg := Config{URL: "https://gitlab.lan", ClientID: "id", Proxy: " http://proxy.lan:3128 ", ProxyUsername: " alice "}
	if err := service.Save(cfg, CredentialsPatch{ProxyPassword: stringPtr("proxy-s3cret")}); err != nil {
		t.Fatal(err)
	}
	settings := service.Settings()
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

	if err := service.Save(cfg, CredentialsPatch{ProxyPassword: stringPtr("")}); err != nil || service.Settings().HasProxyPassword {
		t.Fatalf("mot de passe non effacé : %v", err)
	}
}
