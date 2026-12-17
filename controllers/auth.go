package controllers

import (
	"datalchemist/database"
	"datalchemist/models"
	"datalchemist/utils/token"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"golang.org/x/crypto/bcrypt"
)

func Login(c *gin.Context) {
	var input models.Credentials

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	token, err := LoginCheck(input.Username, input.Password)

	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username or password is incorrect."})
		return
	}

	session_duration := viper.GetInt("session")

	c.SetCookie("token", token, session_duration, "/", GetHost(c), secureCookie(c), true)
	c.JSON(http.StatusOK, gin.H{"token": token})

}

func VerifyPassword(password, hashedPassword string) error {
	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password))
}

func LoginCheck(username string, password string) (string, error) {

	var err error

	User, err := database.UserGet(username)
	known := err == nil

	if !known || User.Type == models.LdapUserType {
		// Un inconnu peut être un utilisateur de l'annuaire à sa première
		// connexion : ldapLogin décide s'il a droit à un compte.
		User, err = ldapLogin(username, password, User, known)
		if err != nil {
			log.Println(err)
			return "", err
		}
	} else if User.Type == "local" {
		err = VerifyPassword(password, User.Password)

		if err == bcrypt.ErrMismatchedHashAndPassword {
			// Mauvais mot de passe
			return "", err
		} else if err != nil {
			// Autre erreur
			return "", err
		}
	} else {
		// Un compte servi par un connecteur externe (GitLab) n'a pas de mot de
		// passe à vérifier : il ne se connecte que par son fournisseur.
		return "", fmt.Errorf("user %s does not authenticate with a password", username)
	}

	token, err := token.GenerateToken(uint(User.ID))

	if err != nil {
		return "", err
	}

	return token, nil
}

func CurrentUser(c *gin.Context) {
	user_id, err := token.ExtractTokenID(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	u, err := GetUserByID(user_id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	u.Password = ""

	// Le profil montre à chacun ses propres groupes : nom et description
	// seulement, sans passer par les routes d'administration.
	groups, err := database.GroupsByUser(u.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, currentUser{Users: u, Groups: groups})
}

// currentUser est le compte connecté tel que le rend GET /api/user.
type currentUser struct {
	models.Users
	Groups []models.Groups `json:"groups"`
}

func AdminUser(c *gin.Context) bool {

	user_id, err := token.ExtractTokenID(c)
	if err != nil {
		log.Println(err)
		return false
	}

	isAdmin, err := database.UserIdIsAdmin(user_id)
	if err != nil {
		log.Println(err)
		return false
	}

	return isAdmin
}

func IsAdmin(c *gin.Context) {
	IsAdmin := AdminUser(c)

	c.JSON(http.StatusOK, gin.H{"admin": IsAdmin})
}

func GetUserByID(uid uint) (models.Users, error) {

	u, err := database.UserByIdGet(uid)

	if err != nil {
		return u, err
	}

	u.Password = ""

	return u, nil
}

func AclView(c *gin.Context) bool {
	user_id, err := token.ExtractTokenID(c)
	if err != nil {
		log.Println(err)
		return false
	}

	vid := c.Param("id")

	View, _ := database.ViewGet(vid)

	if View.Protected {
		Access, err := database.AclView(user_id, View.ID)
		if err != nil {
			log.Println(err)
			return false
		}

		return Access
	} else {
		return true
	}
}

func AuthStatus(c *gin.Context) {
	// Extract the user ID from the JWT.
	_, err := token.ExtractTokenID(c)
	if err != nil {
		// If there's an error, the user is not authenticated.
		c.JSON(http.StatusUnauthorized, gin.H{"authenticated": false})
		return
	}

	// Obtenez la valeur actuelle du cookie
	token, err := c.Cookie("token")
	if err != nil {
		// Gérer l'erreur (par exemple, si le cookie n'existe pas)
		return
	}

	// Réémettez le cookie avec une nouvelle durée de validité
	session_duration := viper.GetInt("session")
	c.SetCookie("token", token, session_duration, "/", GetHost(c), secureCookie(c), true)

	// If we got a user ID without any errors, the user is authenticated.
	c.JSON(http.StatusOK, gin.H{"authenticated": true})
}

func Logout(c *gin.Context) {
	c.SetCookie("token", "", -1, "/", GetHost(c), secureCookie(c), true)
	c.String(http.StatusOK, "Cookie has been deleted")
}

func GetHost(c *gin.Context) string {
	host := c.Request.Host
	if strings.Contains(host, ":") {
		host = strings.Split(host, ":")[0]
	}

	return host
}
