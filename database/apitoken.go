package database

import (
	"datalchemist/models"
	"errors"
	"time"
)

// ErrApiTokenNotFound signale un jeton inconnu, révoqué ou expiré : l'appelant
// n'a pas à savoir lequel des trois.
var ErrApiTokenNotFound = errors.New("api token not found")

// apiTokenTouchInterval évite d'écrire en base à chaque requête : la date de
// dernière utilisation n'a pas besoin d'être plus précise qu'à la minute.
const apiTokenTouchInterval = time.Minute

func ApiTokenAdd(apiToken models.Api_tokens) (models.Api_tokens, error) {
	db, err := OpenGorm()
	if err != nil {
		return apiToken, err
	}
	err = db.Create(&apiToken).Error
	return apiToken, err
}

// ApiTokenByHash renvoie le jeton actif correspondant à l'empreinte et met à
// jour sa date de dernière utilisation.
func ApiTokenByHash(hash string, now time.Time) (models.Api_tokens, error) {
	var apiToken models.Api_tokens
	db, err := OpenGorm()
	if err != nil {
		return apiToken, err
	}

	// Find plutôt que First : un jeton inconnu est un cas courant (faute de
	// frappe, jeton révoqué), il n'a pas à remplir le journal d'erreurs gorm.
	res := db.Where("hash = ?", hash).Limit(1).Find(&apiToken)
	if res.Error != nil {
		return apiToken, res.Error
	}
	if res.RowsAffected == 0 {
		return apiToken, ErrApiTokenNotFound
	}
	if apiToken.ExpiresAt != nil && !now.Before(*apiToken.ExpiresAt) {
		return apiToken, ErrApiTokenNotFound
	}

	if apiToken.LastUsedAt == nil || now.Sub(*apiToken.LastUsedAt) >= apiTokenTouchInterval {
		db.Model(&models.Api_tokens{}).Where("id = ?", apiToken.ID).UpdateColumn("last_used_at", now)
		apiToken.LastUsedAt = &now
	}

	return apiToken, nil
}

// ApiTokensByUser liste les jetons d'un utilisateur, les plus récents d'abord.
func ApiTokensByUser(uid uint) ([]models.Api_tokens, error) {
	var apiTokens []models.Api_tokens
	db, err := OpenGorm()
	if err != nil {
		return apiTokens, err
	}
	err = db.Where("user = ?", uid).Order("id desc").Find(&apiTokens).Error
	return apiTokens, err
}

// ApiTokensAll liste les jetons de tous les utilisateurs, pour l'administration.
func ApiTokensAll() ([]models.Api_tokens, error) {
	var apiTokens []models.Api_tokens
	db, err := OpenGorm()
	if err != nil {
		return apiTokens, err
	}
	err = db.Order("id desc").Find(&apiTokens).Error
	return apiTokens, err
}

// ApiTokenDelete révoque un jeton. Avec owner non nul, seul un jeton de cet
// utilisateur peut l'être : un utilisateur ne révoque pas ceux des autres.
func ApiTokenDelete(id uint, owner uint) (int64, error) {
	db, err := OpenGorm()
	if err != nil {
		return 0, err
	}
	query := db.Where("id = ?", id)
	if owner != 0 {
		query = query.Where("user = ?", owner)
	}
	res := query.Delete(&models.Api_tokens{})
	return res.RowsAffected, res.Error
}
