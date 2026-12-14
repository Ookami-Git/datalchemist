// routes.go
package routes

import (
	"datalchemist/apidocs"
	"datalchemist/controllers"
	"datalchemist/handlers"
	"datalchemist/mcpserver"
	"datalchemist/middlewares"
	"datalchemist/utils/gitsync"

	"github.com/gin-gonic/gin"
)

func SetupRoutes(r *gin.Engine) {

	// Serveur MCP pour les assistants IA : authentifié par jeton API, chaque
	// outil rejoue un appel à l'API ci-dessous avec les droits de l'utilisateur.
	r.Any("/mcp", gin.WrapH(mcpserver.Handler(r)))

	public := r.Group("/")
	{
		public.GET("/api/parameters", handlers.ParametersGet)

		public.GET("/api/setup", handlers.SetupStatus)
		public.POST("/api/setup", handlers.SetupAdmin)

		public.POST("/api/auth/login", controllers.Login)
		// Authentification GitLab : la redirection et son retour sont publics,
		// c'est le state en cookie qui lie les deux.
		public.GET("/api/auth/gitlab", controllers.GitlabLogin)
		public.GET("/api/auth/gitlab/callback", controllers.GitlabCallback)
		public.GET("/api/auth/logout", controllers.Logout)
		public.GET("/api/auth/status", controllers.AuthStatus)

		// Webhook GitLab/GitHub : authentifié par son secret, pas par session.
		public.POST("/api/webhook/git", handlers.ConnectorGitWebhook)
	}

	acl := r.Group("/")
	{
		//Require Auth
		acl.Use(middlewares.JwtAuthMiddleware())
		//Access control
		acl.Use(middlewares.AclViewMiddleware())

		acl.GET("/api/view/:id", handlers.ViewGet)
		acl.GET("/api/view/:id/items", handlers.ViewItems)
		acl.GET("/api/data/view/:id", handlers.ViewData)
		acl.GET("/api/data/view/:id/stream", handlers.ViewDataStream)
	}

	protected := r.Group("/")
	{
		//Require Auth
		protected.Use(middlewares.JwtAuthMiddleware())

		protected.GET("/api/user", controllers.CurrentUser)
		protected.PUT("/api/user", handlers.UserSelfUpdate)
		protected.POST("/api/user/password", middlewares.SessionOnlyMiddleware(), handlers.UserPasswordUpdate)
		// Jetons API : gérés uniquement depuis une session, jamais par un jeton.
		protected.GET("/api/user/tokens", middlewares.SessionOnlyMiddleware(), handlers.ApiTokenList)
		protected.POST("/api/user/tokens", middlewares.SessionOnlyMiddleware(), handlers.ApiTokenCreate)
		protected.DELETE("/api/user/tokens/:id", middlewares.SessionOnlyMiddleware(), handlers.ApiTokenRevoke)
		protected.GET("/api/auth/isadmin", controllers.IsAdmin)
		// Spécification OpenAPI, lue par la page de documentation et les IA.
		protected.GET("/api/openapi.yaml", apidocs.Handler)
		protected.GET("/api/guide", apidocs.GuideHandler)

		//Require Auth + Admin
		protected.Use(middlewares.AdminMiddleware())
		// Toute écriture sur le contenu réveille la synchronisation Git.
		protected.Use(middlewares.ContentChangeNotifier(gitsync.Touch))

		protected.GET("/api/data/item/:itemid", handlers.ItemData)
		protected.GET("/api/data/item/:itemid/stream", handlers.ItemDataStream)
		protected.GET("/api/data/source/:sourceid", handlers.SourceData)
		protected.GET("/api/data/source/:sourceid/debug", handlers.SourceDataDebug)

		protected.DELETE("/api/source/:id", handlers.SourceDelete)
		protected.POST("/api/source", handlers.SourceUpdate)
		protected.POST("/api/source/:id/duplicate", handlers.SourceDuplicate)
		protected.GET("/api/source/:id", handlers.SourceGet)
		protected.GET("/api/source/sources/:id", handlers.SourceSourcesList)
		protected.GET("/api/sources", handlers.SourceList)
		protected.POST("/api/source/require", handlers.SourceAddRequire)
		protected.DELETE("/api/source/:id/require/:sid", handlers.SourceDeleteRequire)

		protected.GET("/api/item/:id", handlers.ItemGet)
		protected.DELETE("/api/item/:id", handlers.ItemDelete)
		protected.POST("/api/item", handlers.ItemUpdate)
		protected.POST("/api/item/:id/duplicate", handlers.ItemDuplicate)
		protected.GET("/api/items", handlers.ItemList)
		protected.GET("/api/item/sources/:id", handlers.ItemSourcesList)
		protected.POST("/api/item/require", handlers.ItemAddRequire)
		protected.DELETE("/api/item/:id/require/:sid", handlers.ItemDeleteRequire)

		protected.DELETE("/api/view/:id", handlers.ViewDelete)
		protected.POST("/api/view", handlers.ViewAdd)
		protected.POST("/api/view/:id/duplicate", handlers.ViewDuplicate)
		protected.GET("/api/views", handlers.ViewList)

		protected.PUT("/api/parameter/:id", handlers.ParametersUpdate)
		protected.GET("/api/parameters/admin", handlers.AdminParametersGet)

		protected.GET("/api/user/:id", handlers.UserGet)
		protected.POST("/api/user", handlers.UserAdd)
		protected.PUT("/api/user/:id", handlers.UserUpdate)
		protected.DELETE("/api/user/:id", handlers.UserDelete)
		protected.GET("/api/users", handlers.UsersGet)

		protected.POST("/api/group", handlers.GroupAdd)
		protected.PUT("/api/group/:id", handlers.GroupUpdate)
		protected.DELETE("/api/group/:id", handlers.GroupDelete)
		protected.GET("/api/groups", handlers.GroupsGet)

		protected.GET("/api/group/links", handlers.GroupLinksAll)
		protected.GET("/api/group/:id/links", handlers.GroupLinksGet)
		protected.POST("/api/group/:id/links", handlers.GroupLinkAdd)
		protected.DELETE("/api/group/:id/links/:lid", handlers.GroupLinkDelete)

		protected.GET("/api/tokens", middlewares.SessionOnlyMiddleware(), handlers.ApiTokenListAll)
		protected.DELETE("/api/tokens/:id", middlewares.SessionOnlyMiddleware(), handlers.ApiTokenRevokeAny)

		protected.GET("/api/roles/users", handlers.RolesByUsers)
		protected.GET("/api/roles/groups", handlers.RolesByGroups)
		protected.POST("/api/roles", handlers.RolesAdd)
		protected.DELETE("/api/roles/user/:uid/group/:gid", handlers.RolesDelete)

		protected.GET("/api/acl", handlers.AclList)
		protected.POST("/api/acl", handlers.AclAdd)
		protected.DELETE("/api/acl/view/:vid/group/:gid", handlers.AclDelete)

		protected.DELETE("/api/secret/:id", handlers.SecretDelete)
		protected.POST("/api/secret", handlers.SecretAdd)
		protected.PUT("/api/secret/:id", handlers.SecretUpdate)
		protected.GET("/api/secrets", handlers.SecretList)

		protected.POST("/api/export/resolve", handlers.ExportResolve)
		protected.POST("/api/export", handlers.Export)
		protected.POST("/api/import/preview", handlers.ImportPreview)
		protected.POST("/api/import/apply", handlers.ImportApply)

		protected.GET("/api/connector/git", handlers.ConnectorGitGet)
		protected.PUT("/api/connector/git", handlers.ConnectorGitSave)
		protected.GET("/api/connector/git/status", handlers.ConnectorGitStatus)
		protected.POST("/api/connector/git/test", handlers.ConnectorGitTest)
		protected.POST("/api/connector/git/enable", handlers.ConnectorGitEnable)
		protected.POST("/api/connector/git/disable", handlers.ConnectorGitDisable)
		protected.POST("/api/connector/git/sync", handlers.ConnectorGitSync)
		protected.GET("/api/connector/git/conflict/:kind/:id", handlers.ConnectorGitConflict)
		protected.POST("/api/connector/git/conflict/:kind/:id/resolve", handlers.ConnectorGitResolve)

		protected.GET("/api/connector/gitlab", handlers.ConnectorGitlabGet)
		protected.PUT("/api/connector/gitlab", handlers.ConnectorGitlabSave)
		protected.POST("/api/connector/gitlab/test", handlers.ConnectorGitlabTest)
		protected.POST("/api/connector/gitlab/enable", handlers.ConnectorGitlabEnable)
		protected.POST("/api/connector/gitlab/disable", handlers.ConnectorGitlabDisable)

		// L'annuaire LDAP se configure par les paramètres `ldap_*` : seul son
		// test de connexion a une route.
		protected.POST("/api/connector/ldap/test", controllers.ConnectorLdapTest)
	}
}
