// service.go — connecteur GitLab : configuration, activation, et
// authentification des utilisateurs par OAuth2/OpenID Connect.
//
// Le connecteur n'authentifie pas seulement : il décide aussi des
// appartenances. Les groupes locaux, eux, restent déclarés à la main ; seul
// leur lien avec un groupe GitLab est exploité, jamais l'inverse.
package gitlabauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"datalchemist/database"
	"datalchemist/models"
	"datalchemist/utils/proxyconf"
	"datalchemist/utils/secrets"

	"github.com/spf13/viper"
)

// Connector est le type de la ligne de configuration en base.
const Connector = "gitlab"

// UserType est le type des comptes créés par ce connecteur. Un compte de ce
// type ne peut pas se connecter par mot de passe.
const UserType = "gitlab"

// Config est la partie publique de la configuration, stockée en clair.
type Config struct {
	// URL est la racine de l'instance GitLab, https://gitlab.com ou une
	// instance auto-hébergée.
	URL      string `json:"url"`
	ClientID string `json:"client_id"`
	// RedirectURL force l'adresse de retour envoyée à GitLab. Vide, elle est
	// déduite de la requête, ce qui suffit sauf derrière un proxy qui réécrit
	// l'hôte.
	RedirectURL string `json:"redirect_url"`
	// UseAPI demande la lecture des groupes par l'API (scope read_api), seule
	// voie qui donne leur identifiant numérique. Sans elle, seules les claims
	// OIDC sont lues, qui ne portent que des chemins.
	UseAPI bool `json:"use_api"`
	// MinAccessLevel est le niveau d'accès minimal exigé dans un groupe pour
	// que l'appartenance compte (10 Guest, 20 Reporter, 30 Developer,
	// 40 Maintainer, 50 Owner). Zéro accepte toute appartenance.
	MinAccessLevel int `json:"min_access_level"`
	// AutoCreate crée le compte à la première connexion d'un utilisateur
	// inconnu, s'il appartient à au moins un groupe lié. Désactivé, les comptes
	// GitLab se déclarent à la main.
	AutoCreate bool `json:"auto_create"`
	// Proxy est le proxy sortant vers GitLab, sans identifiants. Vide, le
	// connecteur suit HTTP_PROXY, HTTPS_PROXY et NO_PROXY.
	Proxy         string `json:"proxy"`
	ProxyUsername string `json:"proxy_username"`
}

// Niveaux d'accès GitLab acceptés par MinAccessLevel.
var accessLevels = map[int]bool{0: true, 5: true, 10: true, 15: true, 20: true, 25: true, 30: true, 40: true, 50: true}

func (c Config) normalized() Config {
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.ClientID = strings.TrimSpace(c.ClientID)
	c.RedirectURL = strings.TrimSpace(c.RedirectURL)
	if !accessLevels[c.MinAccessLevel] {
		c.MinAccessLevel = 0
	}
	c.Proxy = strings.TrimSpace(c.Proxy)
	c.ProxyUsername = strings.TrimSpace(c.ProxyUsername)
	return c
}

// validate refuse ce que normalized ne peut pas corriger.
func (c Config) validate() error {
	_, err := proxyconf.Parse(c.Proxy)
	return err
}

// endpoint compose une adresse sur l'instance GitLab.
func (c Config) endpoint(path string) string { return c.URL + path }

// scopes est ce qui est demandé à GitLab : openid pour l'identité, read_api
// seulement si les groupes sont lus par l'API.
func (c Config) scopes() string {
	scopes := []string{"openid", "profile", "email"}
	if c.UseAPI {
		scopes = append(scopes, "read_api")
	}
	return strings.Join(scopes, " ")
}

// Credentials est la partie sensible, chiffrée en base avec la clé de
// l'instance et jamais renvoyée au client.
type Credentials struct {
	ClientSecret  string `json:"client_secret"`
	ProxyPassword string `json:"proxy_password"`
}

// CredentialsPatch modifie les identifiants champ par champ : nil conserve la
// valeur en place, une chaîne vide l'efface.
type CredentialsPatch struct {
	ClientSecret  *string `json:"client_secret"`
	ProxyPassword *string `json:"proxy_password"`
}

func (c Credentials) apply(patch CredentialsPatch) Credentials {
	if patch.ClientSecret != nil {
		c.ClientSecret = strings.TrimSpace(*patch.ClientSecret)
	}
	if patch.ProxyPassword != nil {
		c.ProxyPassword = *patch.ProxyPassword
	}
	return c
}

// Settings est ce que l'interface reçoit : la configuration publique et la
// présence, pas la valeur, du secret d'application.
type Settings struct {
	Config          Config `json:"config"`
	Enabled         bool   `json:"enabled"`
	HasClientSecret  bool   `json:"has_client_secret"`
	HasProxyPassword bool   `json:"has_proxy_password"`
}

// Status est l'état courant du connecteur.
type Status struct {
	// Available : la clé de secrets de l'instance est présente, condition pour
	// stocker le secret d'application.
	Available    bool       `json:"available"`
	Enabled      bool       `json:"enabled"`
	Configured   bool       `json:"configured"`
	LastLogin    string     `json:"last_login"`
	LastLoginAt  *time.Time `json:"last_login_at"`
	LastError    string     `json:"last_error"`
	LastErrorAt  *time.Time `json:"last_error_at"`
	MappedGroups int        `json:"mapped_groups"`
}

// Probe est le résultat d'un test de configuration.
type Probe struct {
	Reachable bool   `json:"reachable"`
	Issuer    string `json:"issuer"`
	Error     string `json:"error"`
}

// Erreurs de service destinées au client.
var (
	ErrUnavailable    = errors.New("la clé de secrets de l'instance est requise pour le connecteur GitLab")
	ErrNotConfigured  = errors.New("l'adresse de l'instance GitLab et l'identifiant d'application sont requis")
	ErrNotEnabled     = errors.New("le connecteur GitLab n'est pas activé")
	ErrNoClientSecret = errors.New("le secret d'application GitLab n'est pas enregistré")
	ErrNoIdentity     = errors.New("GitLab n'a pas renvoyé de nom d'utilisateur")
	ErrNoGroup        = errors.New("aucun groupe GitLab de ce compte n'est lié à un groupe local")
	ErrNoAccount      = errors.New("aucun compte ne porte ce nom et la création automatique est désactivée")
	ErrNameTaken      = errors.New("un compte d'un autre type porte déjà ce nom")
)

// Service porte la configuration du connecteur et l'état de la dernière
// connexion. mu protège l'état partagé entre les requêtes HTTP.
type Service struct {
	mu      sync.Mutex
	enabled bool
	cfg     Config
	creds   Credentials
	status  Status
}

// Default est l'instance utilisée par les handlers et les contrôleurs.
var Default = NewService()

func NewService() *Service { return &Service{} }

// Available dit si l'instance dispose d'une clé de secrets, sans laquelle le
// secret d'application ne pourrait pas être stocké.
func Available() bool { return viper.GetString("secretkey") != "" }

// Enabled dit si l'authentification GitLab est ouverte. L'écran de connexion
// s'en sert pour afficher, ou non, son bouton.
func Enabled() bool { return Default.IsEnabled() }

// Start charge la configuration au démarrage du serveur.
func Start() error { return Default.Load() }

// Load relit la configuration depuis la base. Un secret illisible (clé
// d'instance changée) est considéré absent, avec un avertissement.
func (s *Service) Load() error {
	row, err := database.ConnectorGet(Connector)
	if err != nil {
		return err
	}
	// Une configuration enregistrée avant l'option créait toujours les comptes :
	// absente, elle vaut donc vrai.
	cfg := Config{AutoCreate: true}
	if row.Config != "" {
		if err := json.Unmarshal([]byte(row.Config), &cfg); err != nil {
			return fmt.Errorf("configuration du connecteur GitLab illisible : %w", err)
		}
	}
	creds := Credentials{}
	if row.Credentials != "" && Available() {
		plaintext, err := secrets.Decrypt(row.Credentials, viper.GetString("secretkey"))
		if err != nil {
			log.Print("WARN gitlabauth : secret d'application illisible avec la clé de l'instance, à ressaisir")
		} else if err := json.Unmarshal([]byte(plaintext), &creds); err != nil {
			return fmt.Errorf("secret d'application GitLab illisible : %w", err)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg = cfg.normalized()
	s.creds = creds
	s.enabled = row.Enabled
	if s.enabled && !Available() {
		log.Print("WARN gitlabauth : connecteur activé mais clé de secrets absente, authentification GitLab suspendue")
	}
	return nil
}

// persist écrit la configuration courante en base.
func (s *Service) persist(enabled bool, cfg Config, creds Credentials) error {
	encodedConfig, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	row := models.Connectors{Type: Connector, Enabled: enabled, Config: string(encodedConfig)}
	if creds != (Credentials{}) {
		if !Available() {
			return ErrUnavailable
		}
		plaintext, err := json.Marshal(creds)
		if err != nil {
			return err
		}
		row.Credentials, err = secrets.Encrypt(string(plaintext))
		if err != nil {
			return err
		}
		hash, err := database.ParameterGetValue("secret_hash")
		if err != nil {
			return err
		}
		row.KeyHash = hash.Value
	}
	_, err = database.ConnectorSave(row)
	return err
}

// configured dit si la configuration suffit à lancer une authentification.
func (c Config) configured() bool { return c.URL != "" && c.ClientID != "" }

// IsEnabled dit si le connecteur est activé et utilisable.
func (s *Service) IsEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enabled && s.cfg.configured() && s.creds.ClientSecret != "" && Available()
}

// Settings retourne la configuration publique.
func (s *Service) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Settings{
		Config:          s.cfg,
		Enabled:         s.enabled,
		HasClientSecret:  s.creds.ClientSecret != "",
		HasProxyPassword: s.creds.ProxyPassword != "",
	}
}

// Status retourne une copie de l'état courant.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked()
}

// statusLocked copie l'état ; l'appelant tient mu.
func (s *Service) statusLocked() Status {
	status := s.status
	status.Available = Available()
	status.Enabled = s.enabled
	status.Configured = s.cfg.configured()
	links, err := database.GroupLinksGet(Connector)
	if err == nil {
		groups := map[uint]bool{}
		for _, link := range links {
			groups[link.Gid] = true
		}
		status.MappedGroups = len(groups)
	}
	return status
}

// Save enregistre une nouvelle configuration.
func (s *Service) Save(cfg Config, patch CredentialsPatch) error {
	if !Available() {
		return ErrUnavailable
	}
	cfg = cfg.normalized()
	if err := cfg.validate(); err != nil {
		return err
	}

	s.mu.Lock()
	creds := s.creds.apply(patch)
	enabled := s.enabled
	s.mu.Unlock()

	// Une configuration incomplète ne peut pas rester activée : autant le dire
	// que laisser un bouton de connexion qui échoue.
	if enabled {
		if !cfg.configured() {
			return ErrNotConfigured
		}
		if creds.ClientSecret == "" {
			return ErrNoClientSecret
		}
	}

	if err := s.persist(enabled, cfg, creds); err != nil {
		return err
	}

	s.mu.Lock()
	s.cfg, s.creds = cfg, creds
	s.mu.Unlock()
	return nil
}

// Enable ouvre l'authentification GitLab.
func (s *Service) Enable() (Status, error) {
	if !Available() {
		return s.Status(), ErrUnavailable
	}
	s.mu.Lock()
	cfg, creds := s.cfg, s.creds
	s.mu.Unlock()
	if !cfg.configured() {
		return s.Status(), ErrNotConfigured
	}
	if creds.ClientSecret == "" {
		return s.Status(), ErrNoClientSecret
	}
	if err := s.persist(true, cfg, creds); err != nil {
		return s.Status(), err
	}
	s.mu.Lock()
	s.enabled = true
	s.mu.Unlock()
	return s.Status(), nil
}

// Disable ferme l'authentification GitLab. Les comptes déjà créés et leurs
// appartenances sont laissés en place : c'est à l'administrateur de trancher
// leur sort.
func (s *Service) Disable() error {
	s.mu.Lock()
	cfg, creds := s.cfg, s.creds
	s.mu.Unlock()
	if err := s.persist(false, cfg, creds); err != nil {
		return err
	}
	s.mu.Lock()
	s.enabled = false
	s.mu.Unlock()
	return nil
}

// Test vérifie que l'instance GitLab répond et parle bien OpenID Connect, sans
// rien enregistrer. Les identifiants ne sont pas éprouvés : seul un aller-retour
// avec un vrai utilisateur le ferait. Le proxy, lui, l'est : la découverte
// passe par lui, avec le mot de passe proposé ou, à défaut, celui en place.
func (s *Service) Test(ctx context.Context, cfg Config, patch CredentialsPatch) (Probe, error) {
	cfg = cfg.normalized()
	if cfg.URL == "" {
		return Probe{}, ErrNotConfigured
	}
	s.mu.Lock()
	creds := s.creds.apply(patch)
	s.mu.Unlock()
	client, err := clientFor(cfg, creds)
	if err != nil {
		return Probe{}, err
	}
	issuer, err := discover(ctx, client, cfg)
	if err != nil {
		return Probe{Reachable: false, Error: err.Error()}, nil
	}
	return Probe{Reachable: true, Issuer: issuer}, nil
}

func (s *Service) setError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.status.LastError = err.Error()
	s.status.LastErrorAt = &now
}

func (s *Service) setLogin(username string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.status.LastLogin = username
	s.status.LastLoginAt = &now
	s.status.LastError = ""
	s.status.LastErrorAt = nil
}
