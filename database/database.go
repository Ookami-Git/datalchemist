package database

import (
	"datalchemist/models"
	"datalchemist/utils/generator"
	"errors"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/glebarez/sqlite"
	"github.com/spf13/viper"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var dbGorm *gorm.DB

// Init database (create if not exist)
func Init() error {
	db, err := OpenGorm()
	if err != nil {
		panic("failed to connect database")
	}
	db.AutoMigrate(&models.Parameters{}, &models.Users{}, &models.Groups{}, &models.Sources{}, &models.Views{}, &models.Items{}, &models.Roles{}, &models.Acl{}, &models.Source_require{}, &models.Item_sources{}, &models.View_items{}, &models.Secrets{}, &models.Connectors{}, &models.Sync_states{}, &models.Group_links{}, &models.Api_tokens{})
	// Ajouter les données si elles n'existent pas déjà
	parameters := []*models.Parameters{
		{Name: "name", Value: "datalchemist"},
		{Name: "lang", Value: "en"},
		{Name: "menu", Value: ""},
		{Name: "bg_color_light", Value: "#8e72ad"},
		{Name: "bg_color2_light", Value: "#5e82c0"},
		{Name: "bg_color_dark", Value: "#6a11cb"},
		{Name: "bg_color2_dark", Value: "#2575fc"},
		{Name: "ldap", Value: "false"},
		{Name: "ldap_host", Value: ""},
		{Name: "ldap_port", Value: "389"},
		{Name: "ldap_ssl", Value: "false"},
		{Name: "ldap_skip_verify", Value: "false"},
		{Name: "ldap_base_dn", Value: ""},
		{Name: "ldap_filter", Value: "uid"},
		{Name: "ldap_user", Value: ""},
		{Name: "ldap_password", Value: ""},
		{Name: "ldap_auto_create", Value: "false"},
		{Name: "defaultview", Value: ""},
		{Name: "secret_hash", Value: ""},
		{Name: "secret_salt", Value: generator.String(32)},
		{Name: "secret_salt_session", Value: generator.String(32)},
	}
	for _, p := range parameters {
		var count int64
		db.Model(models.Parameters{}).Where("name = ?", p.Name).Count(&count)
		if count == 0 {
			db.Create(p)
		}
	}
	groups := []*models.Groups{
		{ID: 1, Name: "admin", Description: "Administrator"},
	}
	for _, g := range groups {
		var count int64
		db.Model(models.Groups{}).Where("name = ?", g.Name).Count(&count)
		if count == 0 {
			db.Create(g)
		}
	}
	return nil
}

// Open database

func OpenGorm() (*gorm.DB, error) {
	dbName := viper.GetString("database")
	if dbGorm == nil {
		var err error
		dbGorm, err = gorm.Open(sqlite.Open(dbName), &gorm.Config{})
		if err != nil {
			return nil, err
		}
	}
	return dbGorm, nil
}

func SourceGet(id string) (models.Sources, error) {
	var Source models.Sources

	db, err := OpenGorm()
	if err != nil {
		return Source, err
	}

	err = db.Where("id = ? OR name = ?", id, id).First(&Source).Error

	return Source, err
}

func ViewGet(id string) (models.Views, error) {
	var View models.Views

	db, err := OpenGorm()
	if err != nil {
		return View, err
	}

	err = db.Where("id = ? OR name = ?", id, id).Find(&View).Error

	return View, err
}

func ItemGet(id string) (models.Items, error) {
	var Item models.Items

	db, err := OpenGorm()
	if err != nil {
		return Item, err
	}

	err = db.Where("id = ? OR name = ?", id, id).First(&Item).Error

	return Item, err
}

func SourceDelete(id string) (int, error) {
	var idRes int

	db, err := OpenGorm()
	if err != nil {
		return idRes, err
	}

	res := db.Where("id = ?", id).Delete(&models.Sources{})
	idRes = int(res.RowsAffected)

	return idRes, res.Error
}

func ItemDelete(id string) (int, error) {
	var idRes int

	db, err := OpenGorm()
	if err != nil {
		return idRes, err
	}

	res := db.Where("id = ?", id).Delete(&models.Items{})
	idRes = int(res.RowsAffected)

	return idRes, res.Error
}

func ViewDelete(id string) (int, error) {
	var idRes int

	db, err := OpenGorm()
	if err != nil {
		return idRes, err
	}

	db.Where("view = ?", id).Delete(&models.Acl{})
	res := db.Where("id = ?", id).Delete(&models.Views{})
	idRes = int(res.RowsAffected)

	return idRes, res.Error
}

func ItemSources(id string) ([]models.Sources, error) {
	var Sources []models.Sources

	db, err := OpenGorm()
	if err != nil {
		return Sources, err
	}

	query := db.Table("item_sources").Select("sources.id, sources.name").Joins("JOIN sources ON item_sources.source = sources.id").Where("item_sources.item = (SELECT id FROM items WHERE id = ? OR name = ?)", id, id)

	err = query.Scan(&Sources).Error

	return Sources, err
}

func SourceRequire(id string) ([]models.Sources, error) {
	var Sources []models.Sources

	db, err := OpenGorm()
	if err != nil {
		return Sources, err
	}

	query := db.Table("source_requires").
		Select("sources.id, sources.name").
		Joins("JOIN sources ON require = sources.id").
		Where("source_requires.source = (SELECT id FROM sources WHERE id = ? OR name = ?)", id, id)

	err = query.Scan(&Sources).Error

	return Sources, err
}

func ViewList() ([]models.Views, error) {
	var Views []models.Views

	db, err := OpenGorm()
	if err != nil {
		return Views, err
	}

	query := db.Table("views").Select("*").Order("id")

	err = query.Scan(&Views).Error

	return Views, err
}

func ItemList(full bool) ([]models.Items, error) {
	var Items []models.Items

	db, err := OpenGorm()
	if err != nil {
		return Items, err
	}

	query := db.Table("items")
	if full {
		query = query.Select("id, name, parameters")
	} else {
		query = query.Select("id, name")
	}
	query = query.Order("id")

	err = query.Scan(&Items).Error

	return Items, err
}

func SourceList(full bool) ([]models.Sources, error) {
	var Sources []models.Sources

	db, err := OpenGorm()
	if err != nil {
		return Sources, err
	}

	query := db.Table("sources")
	if full {
		query = query.Select("id, name, json")
	} else {
		query = query.Select("id, name")
	}
	query = query.Order("id")

	err = query.Scan(&Sources).Error

	return Sources, err
}

func ViewAdd(View models.Views) (uint, error) {
	db, err := OpenGorm()
	checkErr(err)

	if View.ID != 0 {
		db.Save(&View)
	} else {
		db.Create(&View)
	}

	return View.ID, db.Error
}

func ItemUpdate(Item models.Items) (uint, error) {
	db, err := OpenGorm()
	checkErr(err)

	if Item.ID != 0 {
		db.Save(&Item)
	} else {
		db.Create(&Item)
	}

	return Item.ID, err
}

func SourceUpdate(Source models.Sources) (uint, error) {
	db, err := OpenGorm()
	checkErr(err)

	if Source.ID != 0 {
		db.Save(&Source)
	} else {
		db.Create(&Source)
	}

	return Source.ID, err
}

// ErrNameTaken signale qu'un nom demandé pour une copie est déjà utilisé.
var ErrNameTaken = errors.New("name already used")

// duplicateName construit un nom de copie unique dans la table donnée :
// « base_1 », puis « base_2 », etc.
func duplicateName(tx *gorm.DB, table string, base string) (string, error) {
	for i := 1; ; i++ {
		name := fmt.Sprintf("%s_%d", base, i)
		var count int64
		if err := tx.Table(table).Where("name = ?", name).Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return name, nil
		}
	}
}

// resolveDuplicateName valide le nom demandé, ou en génère un s'il est vide.
func resolveDuplicateName(tx *gorm.DB, table string, base string, requested string) (string, error) {
	if requested == "" {
		return duplicateName(tx, table, base)
	}
	var count int64
	if err := tx.Table(table).Where("name = ?", requested).Count(&count).Error; err != nil {
		return "", err
	}
	if count > 0 {
		return "", ErrNameTaken
	}
	return requested, nil
}

// SourceDuplicate copie une source et ses liens vers les sources requises.
func SourceDuplicate(id string, requestedName string) (uint, error) {
	db, err := OpenGorm()
	if err != nil {
		return 0, err
	}

	var source models.Sources
	if err := db.Where("id = ? OR name = ?", id, id).First(&source).Error; err != nil {
		return 0, err
	}

	var newID uint
	err = db.Transaction(func(tx *gorm.DB) error {
		name, err := resolveDuplicateName(tx, "sources", source.Name, requestedName)
		if err != nil {
			return err
		}
		duplicate := models.Sources{Name: name, Parameters: source.Parameters, JSON: source.JSON}
		if err := tx.Create(&duplicate).Error; err != nil {
			return err
		}
		var requires []models.Source_require
		if err := tx.Where("source = ?", source.ID).Find(&requires).Error; err != nil {
			return err
		}
		for _, require := range requires {
			link := models.Source_require{Source: duplicate.ID, Require: require.Require}
			if err := tx.Create(&link).Error; err != nil {
				return err
			}
		}
		newID = duplicate.ID
		return nil
	})

	return newID, err
}

// ItemDuplicate copie un item et ses liens vers les sources.
func ItemDuplicate(id string, requestedName string) (uint, error) {
	db, err := OpenGorm()
	if err != nil {
		return 0, err
	}

	var item models.Items
	if err := db.Where("id = ? OR name = ?", id, id).First(&item).Error; err != nil {
		return 0, err
	}

	var newID uint
	err = db.Transaction(func(tx *gorm.DB) error {
		name, err := resolveDuplicateName(tx, "items", item.Name, requestedName)
		if err != nil {
			return err
		}
		duplicate := models.Items{
			Name:       name,
			Parameters: item.Parameters,
			Template:   item.Template,
			Javascript: item.Javascript,
		}
		if err := tx.Create(&duplicate).Error; err != nil {
			return err
		}
		var sources []models.Item_sources
		if err := tx.Where("item = ?", item.ID).Find(&sources).Error; err != nil {
			return err
		}
		for _, source := range sources {
			link := models.Item_sources{Item: duplicate.ID, Source: source.Source}
			if err := tx.Create(&link).Error; err != nil {
				return err
			}
		}
		newID = duplicate.ID
		return nil
	})

	return newID, err
}

// ViewDuplicate copie une vue ; les liens vers les items vivent dans le JSON
// de paramètres (itemid), copié tel quel. Les ACL ne sont pas reprises.
func ViewDuplicate(id string, requestedName string) (uint, error) {
	db, err := OpenGorm()
	if err != nil {
		return 0, err
	}

	var view models.Views
	if err := db.Where("id = ? OR name = ?", id, id).First(&view).Error; err != nil {
		return 0, err
	}

	var newID uint
	err = db.Transaction(func(tx *gorm.DB) error {
		name, err := resolveDuplicateName(tx, "views", view.Name, requestedName)
		if err != nil {
			return err
		}
		duplicate := models.Views{Name: name, Parameters: view.Parameters, Protected: view.Protected}
		if err := tx.Create(&duplicate).Error; err != nil {
			return err
		}
		newID = duplicate.ID
		return nil
	})

	return newID, err
}

func ParametersGet() map[string]interface{} {
	db, err := OpenGorm()
	checkErr(err)

	var parameters []models.Parameters
	db.Find(&parameters)

	Parameters := make(map[string]interface{})

	for _, p := range parameters {
		if !strings.HasPrefix(p.Name, "secret_") {
			Parameters[p.Name] = p.Value
		}
	}

	return Parameters
}

func ParameterGetValue(name string) (models.Parameters, error) {
	var param models.Parameters

	db, err := OpenGorm()
	checkErr(err)

	err = db.Where("name = ?", name).First(&param).Error
	if err != nil {
		return param, err
	}

	return param, nil
}

func ParametersUpdate(Parameters models.Parameters) {
	db, err := OpenGorm()
	checkErr(err)
	db.Save(&Parameters)
}

func UserGet(username string) (models.Users, error) {
	var User models.Users

	db, err := OpenGorm()
	checkErr(err)

	db.Where("name = ?", username).First(&User)

	if User.ID == 0 {
		err = fmt.Errorf("user %s not found", username)
	}

	return User, err
}

func UserAdd(User models.Users) uint {
	db, err := OpenGorm()
	checkErr(err)

	db.Create(&User)

	log.Printf("User added with id %d\n", User.ID)

	return User.ID
}

// BootstrapAdmin creates the first local administrator. It is deliberately
// limited to an empty user database so it cannot be used as a remote reset path.
func BootstrapAdmin(username string, password string) error {
	db, err := OpenGorm()
	if err != nil {
		return err
	}

	if strings.TrimSpace(username) == "" {
		return fmt.Errorf("administrator username cannot be empty")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}

	return db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&models.Users{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("an administrator can only be bootstrapped when no users exist")
		}

		var group models.Groups
		if err := tx.First(&group, 1).Error; err != nil || group.Name != "admin" {
			return fmt.Errorf("administrator group is missing")
		}

		user := models.Users{Name: username, Type: "local", Password: string(hash)}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		return tx.Create(&models.Roles{Gid: group.ID, User: user.ID}).Error
	})
}

// ResetAdminPassword changes the password of an existing local administrator.
// It is intended for the local break-glass command only.
func ResetAdminPassword(username string, password string) error {
	db, err := OpenGorm()
	if err != nil {
		return err
	}

	hash, err := HashPassword(password)
	if err != nil {
		return err
	}

	return db.Transaction(func(tx *gorm.DB) error {
		var user models.Users
		if err := tx.Where("name = ?", username).First(&user).Error; err != nil {
			return fmt.Errorf("administrator %q not found", username)
		}
		if user.Type != "local" {
			return fmt.Errorf("administrator %q is not a local user", username)
		}

		var role models.Roles
		if err := tx.Where("user = ? AND gid = ?", user.ID, 1).First(&role).Error; err != nil {
			return fmt.Errorf("user %q is not an administrator", username)
		}

		return tx.Model(&user).Update("password", string(hash)).Error
	})
}

// PasswordMinLength is the shortest password the application accepts. The web
// interface mirrors this policy in web/src/utils/password.js: keep both in sync.
const PasswordMinLength = 12

// ValidatePassword checks a password chosen by a user against the application
// policy. The returned error is meant to be displayed to that user, so it never
// echoes the password itself.
func ValidatePassword(password string) error {
	if len([]rune(password)) < PasswordMinLength {
		return fmt.Errorf("password must contain at least %d characters", PasswordMinLength)
	}

	var hasLower, hasUpper, hasDigit, hasSpecial bool
	for _, r := range password {
		switch {
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsDigit(r):
			hasDigit = true
		default:
			hasSpecial = true
		}
	}

	switch {
	case !hasLower:
		return fmt.Errorf("password must contain at least one lowercase letter")
	case !hasUpper:
		return fmt.Errorf("password must contain at least one uppercase letter")
	case !hasDigit:
		return fmt.Errorf("password must contain at least one digit")
	case !hasSpecial:
		return fmt.Errorf("password must contain at least one special character")
	}

	return nil
}

// HashPassword enforces the password policy then returns the bcrypt hash to
// store. Every path where a user picks their own password goes through it.
func HashPassword(password string) ([]byte, error) {
	if err := ValidatePassword(password); err != nil {
		return nil, err
	}
	return bcrypt.GenerateFromPassword([]byte(password), 14)
}

func HasUsers() (bool, error) {
	db, err := OpenGorm()
	if err != nil {
		return false, err
	}

	var count int64
	if err := db.Model(&models.Users{}).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func UserUpdate(User models.Users) {
	db, err := OpenGorm()
	checkErr(err)

	db.Updates(&User)
}

func UserDelete(id int) (int, error) {
	db, err := OpenGorm()
	checkErr(err)

	//Clear roles
	db.Where("user = ?", id).Delete(&models.Roles{})
	//Revoke API tokens
	db.Where("user = ?", id).Delete(&models.Api_tokens{})
	//Delete user
	res := db.Where("id = ?", id).Delete(&models.Users{})
	idRes := int(res.RowsAffected)

	return idRes, res.Error
}

func RolesDelete(role models.Roles) {
	db, err := OpenGorm()
	checkErr(err)

	db.Where("gid = ? AND user = ?", role.Gid, role.User).Delete(&models.Roles{})
}

func RolesAdd(role models.Roles) {
	db, err := OpenGorm()
	checkErr(err)

	db.Create(&role)
}

func UsersGet() (map[uint]models.Users, error) {
	usersMap := make(map[uint]models.Users)

	db, err := OpenGorm()
	checkErr(err)

	users := []models.Users{}
	db.Find(&users)

	for _, user := range users {
		// Supprimer le mot de passe
		user.Password = ""
		// Utiliser l'ID de l'utilisateur comme clé dans la map
		usersMap[user.ID] = user
	}

	return usersMap, err
}

func UserByIdGet(uid uint) (models.Users, error) {
	var User models.Users

	db, err := OpenGorm()
	checkErr(err)

	db.Where("id = ?", uid).First(&User)

	if User.ID == 0 {
		err = fmt.Errorf("user id %d not found", uid)
	}

	return User, err
}

func UserIdIsAdmin(uid uint) (bool, error) {
	db, err := OpenGorm()
	if err != nil {
		return false, err
	}

	// Recherche d'un role dont l'utilisateur est membre et dont le groupe est l'administrateur (gid=1)
	var role models.Roles
	db.Where("user = ? AND gid = ?", uid, 1).Find(&role)

	// Si le role est vide alors l'utilisateur n'est pas administrateur
	if role.ID == 0 {
		return false, nil
	}

	// Si le role n'est pas vide alors l'utilisateur est administrateur
	return true, nil
}

func GroupsGet() (map[uint]models.Groups, error) {
	groupsMap := make(map[uint]models.Groups)

	db, err := OpenGorm()
	if err != nil {
		return groupsMap, err
	}

	groups := []models.Groups{}
	db.Find(&groups)

	for _, group := range groups {
		// Utiliser l'ID du groupe comme clé dans la map
		groupsMap[group.ID] = group
	}

	return groupsMap, err
}

// GroupsByUser retourne les groupes dont un utilisateur est membre, par nom.
func GroupsByUser(uid uint) ([]models.Groups, error) {
	groups := []models.Groups{}
	db, err := OpenGorm()
	if err != nil {
		return groups, err
	}
	err = db.Joins("JOIN roles ON roles.gid = groups.id").
		Where("roles.user = ?", uid).
		Group("groups.id").Order("groups.name").
		Find(&groups).Error
	return groups, err
}

func GroupAdd(Group models.Groups) uint {
	db, err := OpenGorm()
	checkErr(err)

	db.Create(&Group)

	log.Printf("Group added with id %d\n", Group.ID)

	return Group.ID
}

func GroupUpdate(Group models.Groups) {
	db, err := OpenGorm()
	checkErr(err)

	db.Save(&Group)
}

func GroupDelete(id int) (int, error) {
	db, err := OpenGorm()
	checkErr(err)

	//Clear roles
	db.Where("gid = ?", id).Delete(&models.Roles{})
	//Clear Acl
	db.Where("gid = ?", id).Delete(&models.Acl{})
	//Clear links vers les groupes externes
	db.Where("gid = ?", id).Delete(&models.Group_links{})
	//Delete user
	res := db.Where("id = ?", id).Delete(&models.Groups{})
	idRes := int(res.RowsAffected)

	return idRes, res.Error
}

func RolesByUsers() (map[int][]int, error) {
	// Utilisation d'une map au lieu d'une slice
	rolesMap := make(map[int][]int)

	db, err := OpenGorm()
	if err != nil {
		return rolesMap, err
	}

	rows, err := db.Raw("SELECT user, gid FROM roles").Rows()
	if err != nil {
		return rolesMap, err
	}
	defer rows.Close()

	for rows.Next() {
		var userID int
		var groupID int
		err = rows.Scan(&userID, &groupID)
		if err != nil {
			return rolesMap, err
		}

		// Ajouter le groupID à la liste des groupes de l'utilisateur correspondant
		rolesMap[userID] = append(rolesMap[userID], groupID)
	}

	return rolesMap, err
}

func RolesByGroups() (map[int][]int, error) {
	rolesMap := make(map[int][]int)

	db, err := OpenGorm()
	if err != nil {
		return rolesMap, err
	}

	rows, err := db.Raw("SELECT user, gid FROM roles").Rows()
	if err != nil {
		return rolesMap, err
	}
	defer rows.Close()

	for rows.Next() {
		var userID int
		var groupID int
		err = rows.Scan(&userID, &groupID)
		if err != nil {
			return rolesMap, err
		}

		rolesMap[groupID] = append(rolesMap[groupID], userID)
	}

	return rolesMap, err
}

func AclView(uid uint, vid uint) (bool, error) {
	db, err := OpenGorm()
	if err != nil {
		log.Print("ERROR opening database :", err)
		return false, err
	}

	type Result struct {
		HasPermission bool
	}

	var result Result

	err = db.Table("acls").
		Select("EXISTS ("+
			"SELECT 1 "+
			"FROM acls "+
			"JOIN groups ON acls.gid = groups.id "+
			"JOIN roles ON groups.id = roles.gid "+
			"WHERE roles.user = ? "+
			"AND acls.view = ? "+
			") AS has_permission", uid, vid).
		Scan(&result).Error

	if err != nil {
		log.Print("ERROR database ACL :", err)
		return false, err
	}

	return result.HasPermission, nil
}

func AclList() (map[string]map[string]map[string][]uint, error) {
	aclMap := make(map[string]map[string]map[string][]uint)

	db, err := OpenGorm()
	if err != nil {
		return aclMap, err
	}

	var results []models.Acl

	err = db.Table("acls").Select("view, gid").Scan(&results).Error
	if err != nil {
		return aclMap, err
	}

	for _, result := range results {
		viewStr := strconv.Itoa(int(result.View))
		if aclMap["views"] == nil {
			aclMap["views"] = make(map[string]map[string][]uint)
		}

		if aclMap["views"][viewStr] == nil {
			aclMap["views"][viewStr] = make(map[string][]uint)
		}

		aclMap["views"][viewStr]["allow_gid"] = append(aclMap["views"][viewStr]["allow_gid"], result.Gid)
	}

	return aclMap, nil
}

func AclDelete(acl models.Acl) {
	db, err := OpenGorm()
	checkErr(err)

	db.Where("gid = ? AND view = ?", acl.Gid, acl.View).Delete(&models.Acl{})
}

func AclAdd(acl models.Acl) {
	db, err := OpenGorm()
	checkErr(err)

	db.Create(&acl)
}

func ItemAddRequire(Require models.Item_sources) {
	db, err := OpenGorm()
	checkErr(err)

	db.Create(&Require)
}

func ItemDeleteRequire(Item string, Source string) {
	db, err := OpenGorm()
	checkErr(err)

	db.Where("item = ? AND source = ?", Item, Source).Delete(&models.Item_sources{})
}

func SourceAddRequire(Require models.Source_require) {
	db, err := OpenGorm()
	checkErr(err)

	db.Create(&Require)
}

func SourceDeleteRequire(Source string, Require string) {
	db, err := OpenGorm()
	checkErr(err)

	db.Where("source = ? AND require = ?", Source, Require).Delete(&models.Source_require{})
}

func checkErr(err error) {
	if err != nil {
		log.Print("ERROR database :", err)
		return
	}
}

func SecretAdd(Secret models.Secrets) error {
	db, err := OpenGorm()
	checkErr(err)

	err = db.Create(&Secret).Error
	checkErr(err)
	return err
}

func SecretUpdate(Secret models.Secrets) error {
	db, err := OpenGorm()
	checkErr(err)

	err = db.Updates(&Secret).Error
	return err
}

func SecretDelete(SecretId int) (int, error) {
	db, err := OpenGorm()
	checkErr(err)

	db.Where("id = ?", SecretId).Delete(&models.Secrets{})
	return SecretId, err
}

func SecretList() ([]models.Secrets, error) {
	var Secrets []models.Secrets

	db, err := OpenGorm()
	if err != nil {
		return Secrets, err
	}

	query := db.Table("secrets").Select("id, name").Order("id")

	err = query.Scan(&Secrets).Error

	return Secrets, err
}

func SecretsGet() ([]models.Secrets, error) {
	var Secrets []models.Secrets

	db, err := OpenGorm()
	if err != nil {
		return Secrets, err
	}

	err = db.Find(&Secrets).Error

	return Secrets, err
}

// Transaction expose une transaction gorm aux appelants qui doivent écrire
// plusieurs tables de façon atomique. L'import s'en sert : une archive à moitié
// appliquée laisserait des références pendantes, pire que pas d'import du tout.
func Transaction(operation func(tx *gorm.DB) error) error {
	db, err := OpenGorm()
	if err != nil {
		return err
	}
	return db.Transaction(operation)
}

// SourceDependents liste les objets et les sources qui dépendent d'une source,
// pour prévenir l'utilisateur avant qu'un import ne l'écrase.
func SourceDependents(sourceID uint) ([]string, []string, error) {
	var items []string
	var sources []string

	db, err := OpenGorm()
	if err != nil {
		return items, sources, err
	}

	err = db.Table("item_sources").
		Select("items.name").
		Joins("JOIN items ON item_sources.item = items.id").
		Where("item_sources.source = ?", sourceID).
		Order("items.name").
		Scan(&items).Error
	if err != nil {
		return items, sources, err
	}

	err = db.Table("source_requires").
		Select("sources.name").
		Joins("JOIN sources ON source_requires.source = sources.id").
		Where("source_requires.require = ?", sourceID).
		Order("sources.name").
		Scan(&sources).Error

	return items, sources, err
}

// ---- Contenu complet, pour la synchronisation
//
// Les listes destinées à l'interface ne chargent que quelques colonnes ; la
// synchronisation a besoin des entités entières et de leurs liens.

func SourcesAll() ([]models.Sources, error) {
	var sources []models.Sources
	db, err := OpenGorm()
	if err != nil {
		return sources, err
	}
	err = db.Order("id").Find(&sources).Error
	return sources, err
}

func ItemsAll() ([]models.Items, error) {
	var items []models.Items
	db, err := OpenGorm()
	if err != nil {
		return items, err
	}
	err = db.Order("id").Find(&items).Error
	return items, err
}

func SourceRequiresAll() ([]models.Source_require, error) {
	var links []models.Source_require
	db, err := OpenGorm()
	if err != nil {
		return links, err
	}
	err = db.Order("id").Find(&links).Error
	return links, err
}

func ItemSourcesAll() ([]models.Item_sources, error) {
	var links []models.Item_sources
	db, err := OpenGorm()
	if err != nil {
		return links, err
	}
	err = db.Order("id").Find(&links).Error
	return links, err
}

// ---- Connecteurs

// ConnectorGet retourne la configuration d'un connecteur, ou une ligne vide
// (ID 0) s'il n'a jamais été configuré.
func ConnectorGet(kind string) (models.Connectors, error) {
	connector := models.Connectors{Type: kind}
	db, err := OpenGorm()
	if err != nil {
		return connector, err
	}
	err = db.Where("type = ?", kind).Limit(1).Find(&connector).Error
	connector.Type = kind
	return connector, err
}

// ConnectorSave crée ou met à jour la ligne du connecteur, identifiée par son
// type. Tous les champs sont écrits, y compris les booléens à false.
func ConnectorSave(connector models.Connectors) (models.Connectors, error) {
	db, err := OpenGorm()
	if err != nil {
		return connector, err
	}
	existing := models.Connectors{}
	err = db.Where("type = ?", connector.Type).Limit(1).Find(&existing).Error
	if err != nil {
		return connector, err
	}
	connector.ID = existing.ID
	if connector.ID == 0 {
		err = db.Create(&connector).Error
	} else {
		err = db.Model(&models.Connectors{}).Where("id = ?", connector.ID).
			Select("enabled", "config", "credentials", "key_hash").
			Updates(map[string]interface{}{
				"enabled":     connector.Enabled,
				"config":      connector.Config,
				"credentials": connector.Credentials,
				"key_hash":    connector.KeyHash,
			}).Error
	}
	return connector, err
}

// SyncStatesGet charge la base de comparaison d'un connecteur, indexée par
// type puis identifiant d'entité.
func SyncStatesGet(connector string) (map[string]map[uint]string, error) {
	states := map[string]map[uint]string{}
	db, err := OpenGorm()
	if err != nil {
		return states, err
	}
	var rows []models.Sync_states
	if err := db.Where("connector = ?", connector).Find(&rows).Error; err != nil {
		return states, err
	}
	for _, row := range rows {
		if states[row.Kind] == nil {
			states[row.Kind] = map[uint]string{}
		}
		states[row.Kind][row.EntityID] = row.Hash
	}
	return states, nil
}

// SyncStateSet écrit ou efface (hash vide) la base d'une entité dans la
// transaction fournie, ou hors transaction si tx est nil.
func SyncStateSet(tx *gorm.DB, connector, kind string, entityID uint, hash string) error {
	if tx == nil {
		var err error
		tx, err = OpenGorm()
		if err != nil {
			return err
		}
	}
	where := tx.Where("connector = ? AND kind = ? AND entity_id = ?", connector, kind, entityID)
	if hash == "" {
		return where.Delete(&models.Sync_states{}).Error
	}
	result := where.Model(&models.Sync_states{}).Update("hash", hash)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return tx.Create(&models.Sync_states{Connector: connector, Kind: kind, EntityID: entityID, Hash: hash}).Error
	}
	return nil
}

// SyncStatesClear oublie toute la base d'un connecteur : à la désactivation,
// la prochaine activation repart d'une comparaison sans historique.
func SyncStatesClear(connector string) error {
	db, err := OpenGorm()
	if err != nil {
		return err
	}
	return db.Where("connector = ?", connector).Delete(&models.Sync_states{}).Error
}

// ---- Liens vers les groupes d'un fournisseur externe

// ErrUnknownGroup est rendue quand on tente de lier un groupe local qui
// n'existe pas : la déclaration des groupes reste manuelle, aucun groupe n'est
// créé par un connecteur.
var ErrUnknownGroup = errors.New("groupe local inconnu")

// ErrEmptyGroupLink est rendue quand ni l'identifiant ni le chemin du groupe
// externe ne sont renseignés : le lien ne pourrait apparier personne.
var ErrEmptyGroupLink = errors.New("identifiant ou chemin du groupe externe requis")

// GroupLinksGet retourne tous les liens déclarés pour un connecteur.
func GroupLinksGet(connector string) ([]models.Group_links, error) {
	links := []models.Group_links{}
	db, err := OpenGorm()
	if err != nil {
		return links, err
	}
	err = db.Where("connector = ?", connector).Order("gid, id").Find(&links).Error
	return links, err
}

// GroupLinksByGroup retourne les liens d'un seul groupe local.
func GroupLinksByGroup(connector string, gid uint) ([]models.Group_links, error) {
	links := []models.Group_links{}
	db, err := OpenGorm()
	if err != nil {
		return links, err
	}
	err = db.Where("connector = ? AND gid = ?", connector, gid).Order("id").Find(&links).Error
	return links, err
}

// GroupLinkAdd déclare un lien. Le groupe local doit exister ; un lien déjà
// présent est retourné tel quel plutôt que dupliqué.
func GroupLinkAdd(link models.Group_links) (models.Group_links, error) {
	link.ExternalID = strings.TrimSpace(link.ExternalID)
	link.ExternalPath = strings.Trim(strings.TrimSpace(link.ExternalPath), "/")
	if link.ExternalID == "" && link.ExternalPath == "" {
		return link, ErrEmptyGroupLink
	}

	db, err := OpenGorm()
	if err != nil {
		return link, err
	}

	var group models.Groups
	if err := db.Where("id = ?", link.Gid).Limit(1).Find(&group).Error; err != nil {
		return link, err
	}
	if group.ID == 0 {
		return link, ErrUnknownGroup
	}

	existing := models.Group_links{}
	err = db.Where("connector = ? AND gid = ? AND external_id = ? AND external_path = ?",
		link.Connector, link.Gid, link.ExternalID, link.ExternalPath).Limit(1).Find(&existing).Error
	if err != nil {
		return link, err
	}
	if existing.ID != 0 {
		return existing, nil
	}

	err = db.Create(&link).Error
	return link, err
}

// GroupLinkDelete supprime un lien du connecteur.
func GroupLinkDelete(connector string, id uint) (int, error) {
	db, err := OpenGorm()
	if err != nil {
		return 0, err
	}
	res := db.Where("connector = ? AND id = ?", connector, id).Delete(&models.Group_links{})
	return int(res.RowsAffected), res.Error
}

// RolesSyncFromConnector aligne les appartenances d'un utilisateur sur ce que
// le fournisseur externe a répondu. Seuls les groupes cités dans le mapping du
// connecteur sont touchés : une appartenance attribuée à la main à un groupe
// non mappé n'est jamais retirée.
func RolesSyncFromConnector(connector string, uid uint, granted []uint) ([]uint, []uint, error) {
	db, err := OpenGorm()
	if err != nil {
		return nil, nil, err
	}

	links, err := GroupLinksGet(connector)
	if err != nil {
		return nil, nil, err
	}
	mapped := map[uint]bool{}
	for _, link := range links {
		mapped[link.Gid] = true
	}

	grantedSet := map[uint]bool{}
	for _, gid := range granted {
		if mapped[gid] {
			grantedSet[gid] = true
		}
	}

	roles := []models.Roles{}
	if err := db.Where("user = ?", uid).Find(&roles).Error; err != nil {
		return nil, nil, err
	}
	current := map[uint]bool{}
	for _, role := range roles {
		current[role.Gid] = true
	}

	added := []uint{}
	for gid := range grantedSet {
		if current[gid] {
			continue
		}
		if err := db.Create(&models.Roles{Gid: gid, User: uid}).Error; err != nil {
			return added, nil, err
		}
		added = append(added, gid)
	}

	removed := []uint{}
	for gid := range current {
		if !mapped[gid] || grantedSet[gid] {
			continue
		}
		if err := db.Where("gid = ? AND user = ?", gid, uid).Delete(&models.Roles{}).Error; err != nil {
			return added, removed, err
		}
		removed = append(removed, gid)
	}

	sort.Slice(added, func(i, j int) bool { return added[i] < added[j] })
	sort.Slice(removed, func(i, j int) bool { return removed[i] < removed[j] })
	return added, removed, nil
}
