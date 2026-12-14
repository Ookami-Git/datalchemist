package token

import (
	"datalchemist/database"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/spf13/viper"
)

func GetSalt() (string) {
	param, err := database.ParameterGetValue("secret_salt_session")
	if err != nil {
		panic(fmt.Sprintf("failed to get secret_salt: %v", err))
	}
	return param.Value
}
func GenerateToken(user_id uint) (string, error) {
	token_lifespan := viper.GetInt("session")

	claims := jwt.MapClaims{}
	claims["authorized"] = true
	claims["user_id"] = user_id
	claims["exp"] = time.Now().Add(time.Minute * time.Duration(token_lifespan)).Unix()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	return token.SignedString([]byte(GetSalt()))
}

// TokenValid vérifie que la requête porte une session ou un jeton API valide.
func TokenValid(c *gin.Context) error {
	_, _, err := Authenticate(c)
	return err
}

func ExtractToken(c *gin.Context) string {
	token, _ := c.Cookie("token")

	if token != "" {
		return token
	}
	bearerToken := c.Request.Header.Get("Authorization")
	if len(strings.Split(bearerToken, " ")) == 2 {
		return strings.Split(bearerToken, " ")[1]
	}
	return ""
}

// ExtractTokenID renvoie l'utilisateur de la requête, session ou jeton API.
// Derrière le middleware d'authentification, il est lu dans le contexte.
func ExtractTokenID(c *gin.Context) (uint, error) {
	if value, ok := c.Get(ContextUserID); ok {
		if uid, ok := value.(uint); ok {
			return uid, nil
		}
	}
	uid, _, err := Authenticate(c)
	return uid, err
}

func jwtUserID(tokenString string) (uint, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(GetSalt()), nil
	})
	if err != nil {
		return 0, err
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if ok && token.Valid {
		uid, err := strconv.ParseUint(fmt.Sprintf("%.0f", claims["user_id"]), 10, 32)
		if err != nil {
			return 0, err
		}
		return uint(uid), nil
	}
	return 0, nil
}
