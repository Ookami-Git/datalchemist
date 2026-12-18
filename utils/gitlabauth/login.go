// login.go — la connexion elle-même : préparation de la redirection vers
// GitLab, traitement du retour, appariement des groupes et création du compte.
package gitlabauth

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"datalchemist/database"
	"datalchemist/models"
)

// Begin prépare une demande d'autorisation : l'adresse vers laquelle rediriger
// le navigateur, le state qui l'identifie et le verifier PKCE. Les deux
// derniers sont à conserver côté client, le temps de l'aller-retour.
func (s *Service) Begin(redirect string) (string, string, string, error) {
	s.mu.Lock()
	enabled, cfg, creds := s.enabled, s.cfg, s.creds
	s.mu.Unlock()

	if !enabled {
		return "", "", "", ErrNotEnabled
	}
	if !Available() {
		return "", "", "", ErrUnavailable
	}
	if !cfg.configured() {
		return "", "", "", ErrNotConfigured
	}
	if creds.ClientSecret == "" {
		return "", "", "", ErrNoClientSecret
	}

	state, err := newRandom()
	if err != nil {
		return "", "", "", err
	}
	verifier, err := newRandom()
	if err != nil {
		return "", "", "", err
	}
	return authorizeURL(cfg, s.RedirectURL(redirect), state, verifier), state, verifier, nil
}

// RedirectURL retourne l'adresse de retour à annoncer à GitLab : celle forcée
// dans la configuration si elle existe, sinon celle déduite de la requête.
// GitLab exige qu'elle soit identique à l'autorisation et à l'échange du code.
func (s *Service) RedirectURL(derived string) string {
	s.mu.Lock()
	configured := s.cfg.RedirectURL
	s.mu.Unlock()
	if configured != "" {
		return configured
	}
	return derived
}

// Authenticate traite le retour de GitLab : échange du code, lecture de
// l'identité et des groupes, appariement avec les groupes locaux, puis mise à
// jour du compte. Avec la création automatique, un compte est créé si
// l'utilisateur est inconnu, mais seulement s'il appartient à au moins un
// groupe GitLab lié : le mapping fait office de liste d'autorisation. Aucun groupe local n'est jamais créé.
func (s *Service) Authenticate(ctx context.Context, code, verifier, derivedRedirect string) (models.Users, error) {
	s.mu.Lock()
	enabled, cfg, creds := s.enabled, s.cfg, s.creds
	s.mu.Unlock()

	if !enabled {
		return models.Users{}, ErrNotEnabled
	}
	if !cfg.configured() {
		return models.Users{}, ErrNotConfigured
	}
	if creds.ClientSecret == "" {
		return models.Users{}, ErrNoClientSecret
	}

	client, err := clientFor(cfg, creds)
	if err != nil {
		s.setError(err)
		return models.Users{}, err
	}

	token, err := exchange(ctx, client, cfg, creds, code, verifier, s.RedirectURL(derivedRedirect))
	if err != nil {
		s.setError(err)
		return models.Users{}, err
	}

	identity, err := fetchIdentity(ctx, client, cfg, token)
	if err != nil {
		s.setError(err)
		return models.Users{}, err
	}

	links, err := database.GroupLinksGet(Connector)
	if err != nil {
		s.setError(err)
		return models.Users{}, err
	}
	granted := Match(links, identity)
	if len(granted) == 0 {
		err := fmt.Errorf("%w (%s)", ErrNoGroup, identity.Username)
		s.setError(err)
		return models.Users{}, err
	}

	user, err := database.UserGet(identity.Username)
	if err != nil {
		if !cfg.AutoCreate {
			err := fmt.Errorf("%w (%s)", ErrNoAccount, identity.Username)
			s.setError(err)
			return models.Users{}, err
		}
		user = models.Users{Name: identity.Username, Type: UserType}
		user.ID = database.UserAdd(user)
		if user.ID == 0 {
			err := fmt.Errorf("création du compte %s impossible", identity.Username)
			s.setError(err)
			return models.Users{}, err
		}
	} else if user.Type != UserType {
		err := fmt.Errorf("%w : %s (%s)", ErrNameTaken, identity.Username, user.Type)
		s.setError(err)
		return models.Users{}, err
	}

	if _, _, err := database.RolesSyncFromConnector(Connector, user.ID, granted); err != nil {
		s.setError(err)
		return models.Users{}, err
	}

	s.setLogin(identity.Username)
	return user, nil
}

// Match retourne les groupes locaux accordés à cette identité : un lien
// apparie dès que son identifiant de groupe GitLab, ou son chemin, figure dans
// ce que GitLab a répondu. Les deux sont comparés, ce qui laisse un mapping
// déclaré par identifiant fonctionner en mode claims et l'inverse.
func Match(links []models.Group_links, identity Identity) []uint {
	ids := map[string]bool{}
	for _, id := range identity.GroupIDs {
		ids[id] = true
	}
	paths := map[string]bool{}
	for _, path := range identity.GroupPaths {
		paths[strings.ToLower(path)] = true
	}

	matched := map[uint]bool{}
	for _, link := range links {
		if link.ExternalID != "" && ids[strings.TrimSpace(link.ExternalID)] {
			matched[link.Gid] = true
			continue
		}
		if link.ExternalPath != "" && paths[strings.ToLower(strings.Trim(strings.TrimSpace(link.ExternalPath), "/"))] {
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
