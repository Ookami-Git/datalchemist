package database

import (
	"errors"
	"path/filepath"
	"strconv"
	"testing"

	"datalchemist/models"

	"github.com/spf13/viper"
	"golang.org/x/crypto/bcrypt"
)

func TestBootstrapAndResetAdmin(t *testing.T) {
	dbGorm = nil
	viper.Set("database", filepath.Join(t.TempDir(), "test.sqlite"))
	defer func() { dbGorm = nil }()

	if err := Init(); err != nil {
		t.Fatalf("initialize database: %v", err)
	}
	hasUsers, err := HasUsers()
	if err != nil {
		t.Fatalf("check users: %v", err)
	}
	if hasUsers {
		t.Fatal("a new database must not contain a default user")
	}

	if err := BootstrapAdmin("operator", "Initial-Password1"); err != nil {
		t.Fatalf("bootstrap administrator: %v", err)
	}
	if err := BootstrapAdmin("second", "Another-Password1"); err == nil {
		t.Fatal("bootstrapping must fail after the first user exists")
	}

	user, err := UserGet("operator")
	if err != nil {
		t.Fatalf("load bootstrapped administrator: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte("Initial-Password1")); err != nil {
		t.Fatalf("verify bootstrapped password: %v", err)
	}
	isAdmin, err := UserIdIsAdmin(user.ID)
	if err != nil || !isAdmin {
		t.Fatalf("bootstrapped user is not an administrator: admin=%t, err=%v", isAdmin, err)
	}

	if err := ResetAdminPassword("operator", "Replacement-Password1"); err != nil {
		t.Fatalf("reset administrator password: %v", err)
	}
	user, err = UserGet("operator")
	if err != nil {
		t.Fatalf("load reset administrator: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte("Replacement-Password1")); err != nil {
		t.Fatalf("verify reset password: %v", err)
	}
}

func TestValidatePassword(t *testing.T) {
	rejected := map[string]string{
		"too short":    "Short-1a",
		"no lowercase": "UPPERCASE-123",
		"no uppercase": "lowercase-123",
		"no digit":     "NoDigitHere-x",
		"no special":   "NoSpecialHere1",
		"empty":        "",
	}
	for reason, password := range rejected {
		if err := ValidatePassword(password); err == nil {
			t.Errorf("password %q was accepted (%s)", password, reason)
		}
	}

	for _, password := range []string{"Initial-Password1", "Sup3r Sécurisé!"} {
		if err := ValidatePassword(password); err != nil {
			t.Errorf("compliant password %q was rejected: %v", password, err)
		}
	}
}

func TestHashPasswordRejectsWeakPassword(t *testing.T) {
	if _, err := HashPassword("too-short"); err == nil {
		t.Fatal("weak administrator password was accepted")
	}
}

func TestDuplicateCopiesEntityAndLinks(t *testing.T) {
	dbGorm = nil
	viper.Set("database", filepath.Join(t.TempDir(), "test.sqlite"))
	defer func() { dbGorm = nil }()

	if err := Init(); err != nil {
		t.Fatalf("initialize database: %v", err)
	}

	baseID, err := SourceUpdate(models.Sources{Name: "dup base", JSON: `{"src":"text"}`})
	if err != nil {
		t.Fatalf("create base source: %v", err)
	}
	sourceID, err := SourceUpdate(models.Sources{Name: "dup source", Parameters: "params", JSON: `{"src":"url"}`})
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	SourceAddRequire(models.Source_require{Source: sourceID, Require: baseID})

	copyID, err := SourceDuplicate(strconv.Itoa(int(sourceID)), "")
	if err != nil {
		t.Fatalf("duplicate source: %v", err)
	}
	if copyID == sourceID || copyID == 0 {
		t.Fatalf("duplicate source id = %d", copyID)
	}
	sourceCopy, err := SourceGet(strconv.Itoa(int(copyID)))
	if err != nil {
		t.Fatalf("load duplicated source: %v", err)
	}
	if sourceCopy.Name != "dup source_1" {
		t.Fatalf("duplicated source name = %q", sourceCopy.Name)
	}
	if sourceCopy.Parameters != "params" || sourceCopy.JSON != `{"src":"url"}` {
		t.Fatalf("duplicated source content = %+v", sourceCopy)
	}
	requires, err := SourceRequire(strconv.Itoa(int(copyID)))
	if err != nil {
		t.Fatalf("load duplicated source requires: %v", err)
	}
	if len(requires) != 1 || requires[0].ID != baseID {
		t.Fatalf("duplicated source requires = %+v, want [%d]", requires, baseID)
	}

	// Un second doublon sans nom doit être suffixé « _2 ».
	secondID, err := SourceDuplicate(strconv.Itoa(int(sourceID)), "")
	if err != nil {
		t.Fatalf("duplicate source twice: %v", err)
	}
	second, err := SourceGet(strconv.Itoa(int(secondID)))
	if err != nil {
		t.Fatalf("load second duplicate: %v", err)
	}
	if second.Name != "dup source_2" {
		t.Fatalf("second duplicate name = %q", second.Name)
	}

	itemID, err := ItemUpdate(models.Items{Name: "dup item", Parameters: "p", Template: "tpl", Javascript: "js"})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}
	ItemAddRequire(models.Item_sources{Item: itemID, Source: sourceID})

	itemCopyID, err := ItemDuplicate(strconv.Itoa(int(itemID)), "custom name")
	if err != nil {
		t.Fatalf("duplicate item: %v", err)
	}
	itemCopy, err := ItemGet(strconv.Itoa(int(itemCopyID)))
	if err != nil {
		t.Fatalf("load duplicated item: %v", err)
	}
	if itemCopy.Name != "custom name" || itemCopy.Template != "tpl" || itemCopy.Javascript != "js" || itemCopy.Parameters != "p" {
		t.Fatalf("duplicated item = %+v", itemCopy)
	}
	itemSources, err := ItemSources(strconv.Itoa(int(itemCopyID)))
	if err != nil {
		t.Fatalf("load duplicated item sources: %v", err)
	}
	if len(itemSources) != 1 || itemSources[0].ID != sourceID {
		t.Fatalf("duplicated item sources = %+v, want [%d]", itemSources, sourceID)
	}

	viewID, err := ViewAdd(models.Views{Name: "dup view", Parameters: `{"version":2,"items":[{"itemid":1}]}`, Protected: true})
	if err != nil {
		t.Fatalf("create view: %v", err)
	}
	viewCopyID, err := ViewDuplicate(strconv.Itoa(int(viewID)), "")
	if err != nil {
		t.Fatalf("duplicate view: %v", err)
	}
	viewCopy, err := ViewGet(strconv.Itoa(int(viewCopyID)))
	if err != nil {
		t.Fatalf("load duplicated view: %v", err)
	}
	if viewCopy.Name != "dup view_1" || viewCopy.Parameters != `{"version":2,"items":[{"itemid":1}]}` || !viewCopy.Protected {
		t.Fatalf("duplicated view = %+v", viewCopy)
	}

	// Un nom demandé déjà pris doit être refusé.
	if _, err := SourceDuplicate(strconv.Itoa(int(sourceID)), "dup base"); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("duplicate with taken name: err = %v, want ErrNameTaken", err)
	}

	if _, err := SourceDuplicate("404404", ""); err == nil {
		t.Fatal("duplicating a missing source must fail")
	}
}

func TestGroupLinksRequireAnExistingGroupAndAValue(t *testing.T) {
	dbGorm = nil
	viper.Set("database", filepath.Join(t.TempDir(), "test.sqlite"))
	defer func() { dbGorm = nil }()

	if err := Init(); err != nil {
		t.Fatalf("initialize database: %v", err)
	}

	gid := GroupAdd(models.Groups{Name: "core"})
	if gid == 0 {
		t.Fatal("create group")
	}

	// La déclaration des groupes reste manuelle : lier un groupe inexistant
	// n'en crée pas un.
	if _, err := GroupLinkAdd(models.Group_links{Connector: "gitlab", Gid: gid + 100, ExternalPath: "datalchemist"}); !errors.Is(err, ErrUnknownGroup) {
		t.Fatalf("lien vers un groupe inconnu : %v", err)
	}
	if _, err := GroupLinkAdd(models.Group_links{Connector: "gitlab", Gid: gid}); !errors.Is(err, ErrEmptyGroupLink) {
		t.Fatalf("lien sans identifiant ni chemin : %v", err)
	}

	// Le chemin est nettoyé, et un doublon ne crée pas de seconde ligne.
	first, err := GroupLinkAdd(models.Group_links{Connector: "gitlab", Gid: gid, ExternalPath: " /datalchemist/core/ "})
	if err != nil {
		t.Fatalf("add link: %v", err)
	}
	if first.ExternalPath != "datalchemist/core" {
		t.Fatalf("chemin non normalisé : %q", first.ExternalPath)
	}
	again, err := GroupLinkAdd(models.Group_links{Connector: "gitlab", Gid: gid, ExternalPath: "datalchemist/core"})
	if err != nil {
		t.Fatalf("add duplicate link: %v", err)
	}
	if again.ID != first.ID {
		t.Fatalf("un doublon doit être rendu tel quel : %d puis %d", first.ID, again.ID)
	}

	// Plusieurs groupes GitLab peuvent alimenter le même groupe local.
	if _, err := GroupLinkAdd(models.Group_links{Connector: "gitlab", Gid: gid, ExternalID: "45"}); err != nil {
		t.Fatalf("add second link: %v", err)
	}
	links, err := GroupLinksByGroup("gitlab", gid)
	if err != nil {
		t.Fatalf("list links: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("deux liens attendus, %d obtenus", len(links))
	}

	// Un lien d'un autre connecteur n'est pas visible, ni supprimable.
	if deleted, err := GroupLinkDelete("autre", first.ID); err != nil || deleted != 0 {
		t.Fatalf("suppression hors connecteur : %d %v", deleted, err)
	}
	if deleted, err := GroupLinkDelete("gitlab", first.ID); err != nil || deleted != 1 {
		t.Fatalf("suppression du lien : %d %v", deleted, err)
	}

	// Supprimer le groupe local emporte ses liens.
	if _, err := GroupDelete(int(gid)); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	links, err = GroupLinksGet("gitlab")
	if err != nil {
		t.Fatalf("list links: %v", err)
	}
	if len(links) != 0 {
		t.Fatalf("les liens du groupe supprimé subsistent : %v", links)
	}
}

func TestGroupsByUserListsOnlyOwnGroups(t *testing.T) {
	dbGorm = nil
	viper.Set("database", filepath.Join(t.TempDir(), "test.sqlite"))
	defer func() { dbGorm = nil }()

	if err := Init(); err != nil {
		t.Fatalf("initialize database: %v", err)
	}

	member := UserAdd(models.Users{Name: "ada", Type: "local"})
	other := UserAdd(models.Users{Name: "bob", Type: "local"})
	zeta := GroupAdd(models.Groups{Name: "zeta", Description: "dernier"})
	alpha := GroupAdd(models.Groups{Name: "alpha"})
	elsewhere := GroupAdd(models.Groups{Name: "elsewhere"})
	if member == 0 || other == 0 || zeta == 0 || alpha == 0 || elsewhere == 0 {
		t.Fatal("create fixtures")
	}
	RolesAdd(models.Roles{Gid: zeta, User: member})
	RolesAdd(models.Roles{Gid: alpha, User: member})
	// Une appartenance en double ne doit pas doubler le groupe.
	RolesAdd(models.Roles{Gid: alpha, User: member})
	RolesAdd(models.Roles{Gid: elsewhere, User: other})

	groups, err := GroupsByUser(member)
	if err != nil {
		t.Fatalf("groups of a member: %v", err)
	}
	if len(groups) != 2 || groups[0].Name != "alpha" || groups[1].Name != "zeta" || groups[1].Description != "dernier" {
		t.Fatalf("groupes inattendus : %+v", groups)
	}

	// Sans groupe, la liste est vide, pas nulle : elle part telle quelle en JSON.
	groups, err = GroupsByUser(member + other + 100)
	if err != nil || groups == nil || len(groups) != 0 {
		t.Fatalf("liste vide attendue : %+v (%v)", groups, err)
	}
}

func TestRolesSyncFromConnectorLeavesManualMembershipsAlone(t *testing.T) {
	dbGorm = nil
	viper.Set("database", filepath.Join(t.TempDir(), "test.sqlite"))
	defer func() { dbGorm = nil }()

	if err := Init(); err != nil {
		t.Fatalf("initialize database: %v", err)
	}

	uid := UserAdd(models.Users{Name: "chloe", Type: "gitlab"})
	mapped := GroupAdd(models.Groups{Name: "core"})
	other := GroupAdd(models.Groups{Name: "readers"})
	manual := GroupAdd(models.Groups{Name: "ops"})
	if uid == 0 || mapped == 0 || other == 0 || manual == 0 {
		t.Fatal("create fixtures")
	}
	for _, gid := range []uint{mapped, other} {
		if _, err := GroupLinkAdd(models.Group_links{Connector: "gitlab", Gid: gid, ExternalPath: "chemin/" + strconv.Itoa(int(gid))}); err != nil {
			t.Fatalf("link group: %v", err)
		}
	}
	// Appartenances de départ : une attribuée à la main hors mapping, une
	// mappée qui n'est plus accordée.
	RolesAdd(models.Roles{Gid: manual, User: uid})
	RolesAdd(models.Roles{Gid: other, User: uid})

	added, removed, err := RolesSyncFromConnector("gitlab", uid, []uint{mapped})
	if err != nil {
		t.Fatalf("sync roles: %v", err)
	}
	if len(added) != 1 || added[0] != mapped {
		t.Fatalf("ajouts inattendus : %v", added)
	}
	if len(removed) != 1 || removed[0] != other {
		t.Fatalf("retraits inattendus : %v", removed)
	}

	roles := []models.Roles{}
	db, err := OpenGorm()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Where("user = ?", uid).Order("gid").Find(&roles).Error; err != nil {
		t.Fatalf("read roles: %v", err)
	}
	gids := []uint{}
	for _, role := range roles {
		gids = append(gids, role.Gid)
	}
	expected := []uint{mapped, manual}
	if mapped > manual {
		expected = []uint{manual, mapped}
	}
	if len(gids) != 2 || gids[0] != expected[0] || gids[1] != expected[1] {
		t.Fatalf("appartenances finales inattendues : %v", gids)
	}

	// Un groupe accordé mais non mappé n'est pas attribué : le mapping est la
	// seule source d'autorité du connecteur.
	added, _, err = RolesSyncFromConnector("gitlab", uid, []uint{manual})
	if err != nil {
		t.Fatalf("sync roles: %v", err)
	}
	if len(added) != 0 {
		t.Fatalf("un groupe non mappé ne doit pas être accordé : %v", added)
	}
}
