// Package proxyconf valide le proxy sortant saisi dans un connecteur. Une
// adresse vide laisse le comportement par défaut, c'est-à-dire les variables
// HTTP_PROXY, HTTPS_PROXY et NO_PROXY du processus.
package proxyconf

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ErrInvalid signale une adresse de proxy que l'administrateur doit corriger.
var ErrInvalid = errors.New("adresse de proxy invalide")

// Parse valide l'adresse saisie. Une valeur vide rend nil sans erreur. Les
// identifiants ont leurs propres champs : les laisser dans l'adresse les
// stockerait en clair avec la configuration publique.
func Parse(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w : %v", ErrInvalid, err)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("%w : l'identifiant et le mot de passe se saisissent dans leurs champs, pas dans l'adresse", ErrInvalid)
	}
	switch parsed.Scheme {
	case "http", "https", "socks5":
	default:
		return nil, fmt.Errorf("%w %q : schéma http, https ou socks5 attendu", ErrInvalid, raw)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("%w %q : hôte manquant", ErrInvalid, raw)
	}
	return parsed, nil
}

// URL compose l'adresse du proxy avec ses identifiants facultatifs. Le mot de
// passe n'est pris en compte qu'avec un identifiant. Rend nil pour une adresse
// vide.
func URL(raw, username, password string) (*url.URL, error) {
	proxy, err := Parse(raw)
	if err != nil || proxy == nil {
		return nil, err
	}
	switch {
	case username != "" && password != "":
		proxy.User = url.UserPassword(username, password)
	case username != "":
		proxy.User = url.User(username)
	}
	return proxy, nil
}
