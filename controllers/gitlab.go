// gitlab.go — authentification par GitLab : redirection vers le fournisseur,
// traitement du retour, puis émission de la session Datalchemist habituelle.
package controllers

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"datalchemist/utils/gitlabauth"
	"datalchemist/utils/token"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

// Routes du connecteur, telles que déclarées dans routes.SetupRoutes. Elles
// servent à retrouver le préfixe sous lequel l'application est servie.
const (
	gitlabLoginRoute    = "api/auth/gitlab"
	gitlabCallbackRoute = "api/auth/gitlab/callback"
)

// oauthCookie transporte le state et le verifier PKCE le temps de
// l'aller-retour vers GitLab. Le state renvoyé par GitLab est comparé à celui
// du cookie : rien n'est mémorisé côté serveur, et le verifier ne quitte pas
// le navigateur.
const (
	oauthCookie       = "gitlab_oauth"
	oauthCookieMaxAge = 600
	// callbackTimeout borne l'échange du code et la lecture des groupes.
	callbackTimeout = 60 * time.Second
)

// GitlabLogin redirige le navigateur vers la page d'autorisation de GitLab.
func GitlabLogin(c *gin.Context) {
	base := appBase(c, gitlabLoginRoute)
	address, state, verifier, err := gitlabauth.Default.Begin(callbackURL(c, base))
	if err != nil {
		redirectToLogin(c, base, err)
		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(oauthCookie, state+":"+verifier, oauthCookieMaxAge, base, GetHost(c), secureCookie(c), true)
	c.Redirect(http.StatusFound, address)
}

// GitlabCallback traite le retour de GitLab et ouvre la session.
func GitlabCallback(c *gin.Context) {
	base := appBase(c, gitlabCallbackRoute)
	state, verifier := takeOauthCookie(c, base)

	if failure := c.Query("error"); failure != "" {
		if description := c.Query("error_description"); description != "" {
			failure = description
		}
		redirectToLogin(c, base, fmt.Errorf("GitLab a refusé la connexion : %s", failure))
		return
	}

	// state vide ou différent : cookie expiré, ou requête qui ne vient pas de
	// la redirection qu'on a émise.
	if state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(c.Query("state"))) != 1 {
		redirectToLogin(c, base, errors.New("requête d'authentification expirée ou invalide, réessayez"))
		return
	}

	code := c.Query("code")
	if code == "" {
		redirectToLogin(c, base, errors.New("GitLab n'a pas renvoyé de code d'autorisation"))
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), callbackTimeout)
	defer cancel()

	user, err := gitlabauth.Default.Authenticate(ctx, code, verifier, callbackURL(c, base))
	if err != nil {
		log.Printf("Authentification GitLab refusée : %v", err)
		redirectToLogin(c, base, err)
		return
	}

	session, err := token.GenerateToken(user.ID)
	if err != nil {
		log.Printf("Émission de la session impossible pour %s : %v", user.Name, err)
		redirectToLogin(c, base, errors.New("session impossible à ouvrir"))
		return
	}

	c.SetCookie("token", session, viper.GetInt("session"), "/", GetHost(c), secureCookie(c), true)
	c.Redirect(http.StatusFound, base+"#/redirect")
}

// takeOauthCookie lit le state et le verifier, et efface le cookie : une
// tentative de connexion ne sert qu'une fois.
func takeOauthCookie(c *gin.Context, base string) (string, string) {
	value, err := c.Cookie(oauthCookie)
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(oauthCookie, "", -1, base, GetHost(c), secureCookie(c), true)
	if err != nil {
		return "", ""
	}
	state, verifier, found := strings.Cut(value, ":")
	if !found {
		return "", ""
	}
	return state, verifier
}

// appBase retourne le préfixe sous lequel l'application est servie, déduit du
// chemin de la requête : l'instance peut vivre derrière un proxy, sur un
// sous-chemin.
func appBase(c *gin.Context, route string) string {
	base := strings.TrimSuffix(c.Request.URL.Path, route)
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	return base
}

// callbackURL reconstruit l'adresse de retour. GitLab exige la même à
// l'autorisation et à l'échange du code, et elle doit figurer telle quelle
// dans la configuration de l'application côté GitLab.
func callbackURL(c *gin.Context, base string) string {
	return fmt.Sprintf("%s://%s%s%s", requestScheme(c), c.Request.Host, base, gitlabCallbackRoute)
}

// requestScheme retrouve le protocole vu par le navigateur, y compris derrière
// un proxy qui termine le TLS.
func requestScheme(c *gin.Context) string {
	if forwarded := c.GetHeader("X-Forwarded-Proto"); forwarded != "" {
		scheme, _, _ := strings.Cut(forwarded, ",")
		if scheme = strings.TrimSpace(scheme); scheme != "" {
			return scheme
		}
	}
	if c.Request.TLS != nil {
		return "https"
	}
	return "http"
}

// secureCookie dit si un cookie doit porter l'attribut Secure : dès que le
// navigateur parle en HTTPS, y compris derrière un proxy qui termine le TLS.
// En HTTP simple (développement, réseau interne), le poser empêcherait le
// navigateur de renvoyer le cookie.
func secureCookie(c *gin.Context) bool {
	return strings.EqualFold(requestScheme(c), "https")
}

// redirectToLogin renvoie l'utilisateur à l'écran de connexion avec un motif
// affichable. Les erreurs attendues du connecteur sont rendues telles quelles :
// elles disent à l'administrateur ce qu'il doit corriger. Les autres sont
// journalisées et résumées.
func redirectToLogin(c *gin.Context, base string, err error) {
	message := err.Error()
	switch {
	case errors.Is(err, gitlabauth.ErrNotEnabled),
		errors.Is(err, gitlabauth.ErrNotConfigured),
		errors.Is(err, gitlabauth.ErrUnavailable),
		errors.Is(err, gitlabauth.ErrNoClientSecret),
		errors.Is(err, gitlabauth.ErrNoGroup),
		errors.Is(err, gitlabauth.ErrNameTaken),
		errors.Is(err, gitlabauth.ErrNoIdentity):
	default:
		// Erreur inattendue : le détail va au journal, l'utilisateur n'a pas
		// besoin d'en connaître les entrailles.
		log.Printf("Connexion GitLab : %v", err)
		message = "authentification GitLab impossible"
	}
	c.Redirect(http.StatusFound, fmt.Sprintf("%s#/login?error=%s", base, url.QueryEscape(message)))
}
