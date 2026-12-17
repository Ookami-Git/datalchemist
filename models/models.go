// models.go
package models

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ---- Database type
type Parameters struct {
	Name  string `gorm:"primary_key"`
	Value string
}

type Users struct {
	ID       uint   `gorm:"primary_key" json:"id"`
	Name     string `gorm:"unique;not null" json:"name"`
	Type     string `gorm:"not null" json:"type"`
	Lang     string `gorm:"default:default" json:"lang"`
	Theme    string `gorm:"default:default" json:"theme"`
	Password string `json:"password"`
}

type Groups struct {
	ID          uint   `gorm:"primary_key" json:"id"`
	Name        string `gorm:"unique;not null" json:"name"`
	Description string `json:"description"`
}

type Roles struct {
	ID   uint `gorm:"primary_key" json:"id"`
	Gid  uint `gorm:"index" json:"group"`
	User uint `gorm:"index" json:"user"`

	Group Groups `gorm:"foreignKey:Gid"`
	User_ Users  `gorm:"foreignKey:User"`
}

type Acl struct {
	ID   uint `gorm:"primary_key" json:"id"`
	View uint `gorm:"index" json:"view"`
	Gid  uint `gorm:"index" json:"gid"`

	View_  Views  `gorm:"foreignKey:View"`
	Group_ Groups `gorm:"foreignKey:Gid"`
}

type Sources struct {
	ID         uint   `gorm:"primary_key" json:"id"`
	Name       string `gorm:"unique;not null" json:"name"`
	Parameters string `json:"parameters"`
	JSON       string `json:"json"`
}

type Source_require struct {
	ID      uint `gorm:"primary_key" json:"id"`
	Source  uint `gorm:"index" json:"source_id"`
	Require uint `gorm:"index" json:"required_source_id"`

	Source_  Sources `gorm:"foreignKey:Source"`
	Require_ Sources `gorm:"foreignKey:Require"`
}

type Items struct {
	ID         uint   `gorm:"primary_key" json:"id"`
	Name       string `gorm:"unique;not null" json:"name"`
	Parameters string `json:"parameters"`
	Template   string `json:"template"`
	Javascript string `json:"javascript"`
}

type Item_sources struct {
	ID     uint `gorm:"primary_key" json:"id"`
	Item   uint `gorm:"index" json:"item_id"`
	Source uint `gorm:"index" json:"source_id"`

	Item_   Items   `gorm:"foreignKey:Item"`
	Source_ Sources `gorm:"foreignKey:Source"`
}

type Views struct {
	ID         uint   `gorm:"primary_key" json:"id"`
	Name       string `gorm:"unique;not null" json:"name"`
	Parameters string `json:"parameters"`
	Protected  bool   `gorm:"default:false" json:"protected"`
}

type View_items struct {
	ID         uint   `gorm:"primary_key" json:"id"`
	View       uint   `gorm:"index" json:"view_id"`
	Item       uint   `gorm:"index" json:"item_id"`
	Parameters string `json:"parameters"`

	View_ Views `gorm:"foreignKey:View"`
	Item_ Items `gorm:"foreignKey:Item"`
}

// --- Other type
type RolesByUsers struct {
	ID     int   `json:"uid"`
	Groups []int `json:"groups"`
}

type RolesByGroups struct {
	ID    int   `json:"gid"`
	Users []int `json:"users"`
}

type MenuItem struct {
	Name     string
	Link     string
	Newtab   bool
	Subitems []MenuItem
}

type Credentials struct {
	Password string `json:"password"`
	Username string `json:"username"`
}

// PasswordChange is the payload of the self-service password change. The
// current password is mandatory: it proves the session belongs to the account.
type PasswordChange struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required"`
}

// UserPreferences is what a user is allowed to change on their own account.
// Name, type and password are deliberately excluded.
type UserPreferences struct {
	Lang  string `json:"lang"`
	Theme string `json:"theme"`
}

type Claims struct {
	Username string `json:"username"`
	jwt.RegisteredClaims
}

type Secrets struct {
	ID      uint   `gorm:"primary_key" json:"id"`
	Name    string `gorm:"unique;not null" json:"name"`
	Secret  string `gorm:"not null" json:"secret"`
	KeyHash string `gorm:"not null" json:"keyhash"`
}

// Connectors est la configuration d'un connecteur externe, une ligne par type
// (le connecteur Git est unique : une synchronisation automatique vers deux
// dépôts n'aurait pas de sens). Config est un JSON public ; Credentials un JSON
// chiffré avec la clé de l'instance (token, passphrase, secret de webhook), qui
// ne quitte jamais le serveur.
type Connectors struct {
	ID          uint   `gorm:"primary_key" json:"id"`
	Type        string `gorm:"unique;not null" json:"type"`
	Enabled     bool   `gorm:"default:false" json:"enabled"`
	Config      string `json:"config"`
	Credentials string `json:"-"`
	KeyHash     string `json:"-"`
}

// Sync_states mémorise, par entité, l'empreinte du contenu tel qu'il était à la
// dernière synchronisation réussie : c'est la « base » de la comparaison à
// trois (local, distant, base) qui distingue une modification d'un conflit.
type Sync_states struct {
	ID        uint   `gorm:"primary_key"`
	Connector string `gorm:"index:idx_sync_state,unique;not null"`
	Kind      string `gorm:"index:idx_sync_state,unique;not null"`
	EntityID  uint   `gorm:"index:idx_sync_state,unique;not null"`
	Hash      string `gorm:"not null"`
}

// L'annuaire LDAP n'a pas de ligne dans Connectors (il se configure par les
// paramètres `ldap_*`) : son nom de connecteur ne sert qu'aux liens de groupes.
const (
	LdapConnector = "ldap"
	LdapUserType  = "ldap"
)

// Group_links lie un groupe local à un groupe d'un fournisseur externe. Le
// couple est libre : un groupe local peut être alimenté par plusieurs groupes
// externes, et un même groupe externe peut alimenter plusieurs groupes locaux.
// Pour GitLab, ExternalID est l'identifiant numérique du groupe, stable au
// renommage comme au déplacement ; ExternalPath son chemin complet, seul
// disponible quand le connecteur n'a que les claims OIDC. L'un des deux
// suffit. Pour LDAP, ExternalPath est le DN du groupe et ExternalID reste vide.
type Group_links struct {
	ID           uint   `gorm:"primary_key" json:"id"`
	Connector    string `gorm:"index:idx_group_link,unique;not null" json:"connector"`
	Gid          uint   `gorm:"index:idx_group_link,unique;not null" json:"gid"`
	ExternalID   string `gorm:"index:idx_group_link,unique" json:"external_id"`
	ExternalPath string `gorm:"index:idx_group_link,unique" json:"external_path"`

	Group_ Groups `gorm:"foreignKey:Gid"`
}

// Api_tokens est un jeton d'accès personnel à l'API. Il agit avec les droits de
// son propriétaire, évalués à chaque requête (admin, ACL), restreints par sa
// portée. Seule l'empreinte SHA-256 est stockée : le jeton en clair n'est
// montré qu'une fois, à sa création.
type Api_tokens struct {
	ID         uint       `gorm:"primary_key" json:"id"`
	User       uint       `gorm:"index;not null" json:"user"`
	Name       string     `gorm:"not null" json:"name"`
	Hash       string     `gorm:"uniqueIndex;not null" json:"-"`
	Prefix     string     `gorm:"not null" json:"prefix"`
	Scope      string     `gorm:"not null" json:"scope"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Portées d'un jeton API : la lecture n'autorise que les requêtes sans effet
// (GET, HEAD), l'écriture tout ce que l'utilisateur peut faire.
const (
	ApiTokenScopeRead  = "read"
	ApiTokenScopeWrite = "write"
)

// ApiTokenInput est la demande de création d'un jeton. Sans expires_at, le
// jeton n'expire pas.
type ApiTokenInput struct {
	Name      string     `json:"name"`
	Scope     string     `json:"scope"`
	ExpiresAt *time.Time `json:"expires_at"`
}
