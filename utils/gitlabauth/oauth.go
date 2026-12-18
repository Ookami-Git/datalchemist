// oauth.go — dialogue avec GitLab : découverte OpenID Connect, échange du code
// d'autorisation (Authorization Code + PKCE) et lecture de l'identité et des
// groupes de l'utilisateur.
package gitlabauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"datalchemist/utils/proxyconf"
)

// requestTimeout borne chaque appel à GitLab : une instance qui cesse de
// répondre ne doit pas retenir une requête de connexion indéfiniment.
const requestTimeout = 30 * time.Second

// clientFor prépare le client HTTP d'une opération avec le proxy du connecteur.
// Sans proxy configuré, le transport par défaut suit HTTP_PROXY, HTTPS_PROXY et
// NO_PROXY.
func clientFor(cfg Config, creds Credentials) (*http.Client, error) {
	proxy, err := proxyconf.URL(cfg.Proxy, cfg.ProxyUsername, creds.ProxyPassword)
	if err != nil {
		return nil, err
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if proxy != nil {
		tr.Proxy = http.ProxyURL(proxy)
	}
	return &http.Client{Timeout: requestTimeout, Transport: tr}, nil
}

// maxBodyBytes borne la lecture d'une réponse : ni un jeton, ni une identité,
// ni une page de groupes ne pèse cela.
const maxBodyBytes = 1 << 20

// groupsPerPage est le maximum accepté par l'API GitLab ; maxGroupPages borne
// la pagination pour qu'un compte membre de milliers de groupes ne fasse pas
// durer la connexion.
const (
	groupsPerPage = 100
	maxGroupPages = 20
)

// Identity est ce que GitLab dit de l'utilisateur qui vient de se connecter.
// GroupIDs n'est rempli que si les groupes ont été lus par l'API ; GroupPaths
// l'est dans les deux cas.
type Identity struct {
	Subject    string
	Username   string
	Email      string
	Name       string
	GroupIDs   []string
	GroupPaths []string
	// Source dit d'où viennent les groupes, « api » ou « claims ».
	Source string
}

// newRandom produit un state ou un verifier PKCE.
func newRandom() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// challenge est le code_challenge S256 du verifier.
func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// authorizeURL est l'adresse vers laquelle le navigateur est redirigé.
func authorizeURL(cfg Config, redirect, state, verifier string) string {
	values := url.Values{}
	values.Set("client_id", cfg.ClientID)
	values.Set("redirect_uri", redirect)
	values.Set("response_type", "code")
	values.Set("state", state)
	values.Set("scope", cfg.scopes())
	values.Set("code_challenge", challenge(verifier))
	values.Set("code_challenge_method", "S256")
	return cfg.endpoint("/oauth/authorize") + "?" + values.Encode()
}

// discover lit le document de découverte OpenID Connect : il prouve que
// l'adresse pointe bien une instance GitLab joignable.
func discover(ctx context.Context, client *http.Client, cfg Config) (string, error) {
	var payload struct {
		Issuer                string `json:"issuer"`
		AuthorizationEndpoint string `json:"authorization_endpoint"`
	}
	if err := get(ctx, client, cfg.endpoint("/.well-known/openid-configuration"), "", &payload); err != nil {
		return "", err
	}
	if payload.AuthorizationEndpoint == "" {
		return "", fmt.Errorf("réponse inattendue : ce n'est pas un fournisseur OpenID Connect")
	}
	return payload.Issuer, nil
}

// exchange échange le code d'autorisation contre un jeton d'accès. Ce jeton
// porte les droits de l'utilisateur qui vient de s'authentifier, pas ceux de
// l'application.
func exchange(ctx context.Context, client *http.Client, cfg Config, creds Credentials, code, verifier, redirect string) (string, error) {
	form := url.Values{}
	form.Set("client_id", cfg.ClientID)
	form.Set("client_secret", creds.ClientSecret)
	form.Set("code", code)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", redirect)
	form.Set("code_verifier", verifier)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.endpoint("/oauth/token"), strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")

	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("GitLab injoignable : %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodyBytes))
	if err != nil {
		return "", err
	}
	var payload struct {
		AccessToken      string `json:"access_token"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	// Un corps illisible n'empêche pas de rendre un message utile : le code
	// HTTP suffit à dire que l'échange a échoué.
	_ = json.Unmarshal(body, &payload)
	if payload.Error != "" {
		if payload.ErrorDescription != "" {
			return "", fmt.Errorf("GitLab a refusé l'échange du code : %s", payload.ErrorDescription)
		}
		return "", fmt.Errorf("GitLab a refusé l'échange du code : %s", payload.Error)
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitLab a répondu %s à l'échange du code", response.Status)
	}
	if payload.AccessToken == "" {
		return "", fmt.Errorf("GitLab n'a pas renvoyé de jeton d'accès")
	}
	return payload.AccessToken, nil
}

// userinfo lit l'identité et, à défaut d'API, les groupes tels que les claims
// OIDC les rapportent. Les claims ne portent que des chemins de groupes.
func userinfo(ctx context.Context, client *http.Client, cfg Config, token string) (Identity, error) {
	var payload struct {
		Sub               string   `json:"sub"`
		Nickname          string   `json:"nickname"`
		PreferredUsername string   `json:"preferred_username"`
		Name              string   `json:"name"`
		Email             string   `json:"email"`
		Groups            []string `json:"groups"`
		Owner             []string `json:"https://gitlab.org/claims/groups/owner"`
		Maintainer        []string `json:"https://gitlab.org/claims/groups/maintainer"`
		Developer         []string `json:"https://gitlab.org/claims/groups/developer"`
	}
	if err := get(ctx, client, cfg.endpoint("/oauth/userinfo"), token, &payload); err != nil {
		return Identity{}, err
	}

	identity := Identity{
		Subject:  payload.Sub,
		Username: firstNonEmpty(payload.PreferredUsername, payload.Nickname),
		Email:    payload.Email,
		Name:     payload.Name,
		Source:   "claims",
	}

	// GitLab n'expose une claim que pour Developer, Maintainer et Owner : un
	// seuil plus bas revient donc à accepter toute appartenance.
	switch {
	case cfg.MinAccessLevel >= 50:
		identity.GroupPaths = dedupe(payload.Owner)
	case cfg.MinAccessLevel >= 40:
		identity.GroupPaths = dedupe(append(payload.Owner, payload.Maintainer...))
	case cfg.MinAccessLevel >= 30:
		identity.GroupPaths = dedupe(append(append(payload.Owner, payload.Maintainer...), payload.Developer...))
	default:
		identity.GroupPaths = dedupe(payload.Groups)
	}
	return identity, nil
}

// apiGroups lit les groupes par l'API, seule voie qui donne leur identifiant
// numérique et permet le filtre exact par niveau d'accès. Exige le scope
// read_api sur l'application OAuth.
func apiGroups(ctx context.Context, client *http.Client, cfg Config, token string) ([]string, []string, error) {
	ids := []string{}
	paths := []string{}
	for page := 1; page <= maxGroupPages; page++ {
		values := url.Values{}
		values.Set("per_page", strconv.Itoa(groupsPerPage))
		values.Set("page", strconv.Itoa(page))
		if cfg.MinAccessLevel > 0 {
			values.Set("min_access_level", strconv.Itoa(cfg.MinAccessLevel))
		}

		batch := []struct {
			ID       int    `json:"id"`
			FullPath string `json:"full_path"`
		}{}
		if err := get(ctx, client, cfg.endpoint("/api/v4/groups")+"?"+values.Encode(), token, &batch); err != nil {
			return nil, nil, err
		}
		for _, group := range batch {
			ids = append(ids, strconv.Itoa(group.ID))
			paths = append(paths, group.FullPath)
		}
		if len(batch) < groupsPerPage {
			break
		}
	}
	return dedupe(ids), dedupe(paths), nil
}

// fetchIdentity assemble l'identité et les groupes selon le mode configuré.
// En mode API, un refus n'est pas contourné en silence : rabattre sur les
// claims retirerait les identifiants numériques, donc l'accès des mappings qui
// s'appuient dessus, sans que personne ne comprenne pourquoi.
func fetchIdentity(ctx context.Context, client *http.Client, cfg Config, token string) (Identity, error) {
	identity, err := userinfo(ctx, client, cfg, token)
	if err != nil {
		return Identity{}, err
	}
	if identity.Username == "" {
		return Identity{}, ErrNoIdentity
	}
	if !cfg.UseAPI {
		return identity, nil
	}
	ids, paths, err := apiGroups(ctx, client, cfg, token)
	if err != nil {
		return Identity{}, fmt.Errorf("lecture des groupes GitLab impossible, le scope read_api est-il accordé à l'application ? (%w)", err)
	}
	identity.GroupIDs = ids
	identity.GroupPaths = paths
	identity.Source = "api"
	return identity, nil
}

// get exécute un GET JSON, éventuellement porteur d'un jeton.
func get(ctx context.Context, client *http.Client, address string, token string, out interface{}) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("GitLab injoignable : %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("GitLab a répondu %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodyBytes))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("réponse GitLab illisible : %w", err)
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// dedupe nettoie une liste de chemins ou d'identifiants : vides retirés,
// doublons écartés, ordre conservé.
func dedupe(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		value = strings.Trim(strings.TrimSpace(value), "/")
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
