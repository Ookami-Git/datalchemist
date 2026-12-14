package controllers

import (
	"crypto/tls"
	"datalchemist/database"
	"datalchemist/models"
	"datalchemist/utils/token"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-ldap/ldap/v3"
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

	c.SetCookie("token", token, session_duration, "/", GetHost(c), false, true)
	c.JSON(http.StatusOK, gin.H{"token": token})

}

func VerifyPassword(password, hashedPassword string) error {
	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password))
}

func LoginCheck(username string, password string) (string, error) {

	var err error

	User, err := database.UserGet(username)

	if err != nil {
		return "", err
	}

	if User.Type == "local" {
		err = VerifyPassword(password, User.Password)

		if err == bcrypt.ErrMismatchedHashAndPassword {
			// Mauvais mot de passe
			return "", err
		} else if err != nil {
			// Autre erreur
			return "", err
		}
	} else if User.Type == "ldap" {
		access, err := ldapAuth(username, password)
		if (!access) || (err != nil) {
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

func ldapAuth(username string, password string) (bool, error) {
	parameters := database.ParametersGet()

	ldapEnable, _ := strconv.ParseBool(parameters["ldap"].(string))
	ldapHost := parameters["ldap_host"].(string)
	ldapPort := parameters["ldap_port"].(string)
	ldapSsl, _ := strconv.ParseBool(parameters["ldap_ssl"].(string))
	ldapSkipVerify, _ := strconv.ParseBool(parameters["ldap_skip_verify"].(string))
	ldapBaseDN := parameters["ldap_base_dn"].(string)
	ldapSearchFilter := parameters["ldap_filter"].(string)
	ldapUser := parameters["ldap_user"].(string)
	ldapPassword := parameters["ldap_password"].(string)

	if !ldapEnable {
		return false, fmt.Errorf("LDAP is not enabled")
	}

	protocol := "ldap"
	if ldapSsl {
		protocol = "ldaps"
	}
	l, err := ldap.DialURL(fmt.Sprintf("%s://%s:%s", protocol, ldapHost, ldapPort), ldap.DialWithTLSConfig(&tls.Config{InsecureSkipVerify: ldapSkipVerify}))
	if err != nil {
		log.Println(err)
		return false, err
	}
	defer l.Close()

	if ldapUser != "" && ldapPassword != "" {
		err = l.Bind(ldapUser, ldapPassword)
		if err != nil {
			log.Println("Failed to bind with service account")
			return false, err
		}
	}

	// Search for the given username
	searchRequest := ldap.NewSearchRequest(
		ldapBaseDN,
		ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 0, false,
		fmt.Sprintf("(&(objectClass=organizationalPerson)(%s=%s))", ldapSearchFilter, ldap.EscapeFilter(username)),
		[]string{"dn"},
		nil,
	)

	sr, err := l.Search(searchRequest)
	if err != nil {
		log.Println(err)
		return false, err
	}

	if len(sr.Entries) != 1 {
		log.Println("User does not exist or too many entries returned")
		return false, err
	}

	userdn := sr.Entries[0].DN

	// Bind as the user to verify their password
	err = l.Bind(userdn, password)
	if err != nil {
		log.Println(err)
		return false, fmt.Errorf("failed to bind user %s", username)
	}

	return true, nil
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

	c.JSON(http.StatusOK, u)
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
	c.SetCookie("token", token, session_duration, "/", GetHost(c), false, true)

	// If we got a user ID without any errors, the user is authenticated.
	c.JSON(http.StatusOK, gin.H{"authenticated": true})
}

func Logout(c *gin.Context) {
	c.SetCookie("token", "", -1, "/", GetHost(c), false, true)
	c.String(http.StatusOK, "Cookie has been deleted")
}

func GetHost(c *gin.Context) string {
	host := c.Request.Host
	if strings.Contains(host, ":") {
		host = strings.Split(host, ":")[0]
	}

	return host
}
