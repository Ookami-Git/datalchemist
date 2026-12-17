# Guide : créer du contenu Datalchemist par l'API ou le MCP

Datalchemist assemble des **sources** de données, les met en forme dans des **objets** (template Nunjucks + JavaScript) et les affiche dans des **vues** (grille GridStack). Ce guide explique comment écrire ces trois entités correctement, que ce soit par l'API REST (`/api`, spec : `GET /api/openapi.yaml`) ou par le serveur MCP (`/mcp`).

## Droits et authentification

- Jeton API `dla_…` en `Authorization: Bearer`, créé dans *Mon compte → Tokens API*. Il agit avec les droits de son propriétaire.
- Un jeton de portée `read` refuse toute écriture (`403 token_read_only`).
- Lire ou écrire les sources et les objets est réservé aux **administrateurs**. Une vue se lit selon ses ACL ; seuls les administrateurs l'écrivent.
- Ne jamais inventer d'identifiants de connexion : les demander à l'utilisateur.

## Correspondance API ↔ MCP

| Intention | API REST | Outil MCP |
| --- | --- | --- |
| Qui suis-je | `GET /api/user`, `GET /api/auth/isadmin` | `whoami` |
| Lister | `GET /api/sources`, `/api/items`, `/api/views` | `list_sources`, `list_items`, `list_views` |
| Lire (ID **ou nom**) | `GET /api/source/:id`, `/api/item/:id`, `/api/view/:id` | `get_source`, `get_item`, `get_view` |
| Liens d'une entité | `GET /api/source/sources/:id`, `GET /api/item/sources/:id` | inclus dans `get_source` / `get_item` |
| Diagnostiquer une source | `GET /api/data/source/:id/debug` | `get_source_data` avec `debug: true` |
| Contexte d'un template | `GET /api/data/item/:id` | `get_item_data` |
| Données d'une vue | `GET /api/data/view/:id` | `get_view_data` |
| Écrire | `POST /api/source`, `/api/item`, `/api/view` | `save_source`, `save_item`, `save_view` |
| Lier | `POST /api/source/require`, `POST /api/item/require` | champs `requires` / `sources` des `save_*` |
| Supprimer | `DELETE /api/source/:id`, `/api/item/:id`, `/api/view/:id` | `delete_source`, `delete_item`, `delete_view` |

### Administration

Le MCP couvre aussi tout ce que l'API permet à un jeton en dehors du contenu. Ces outils agissent tout de suite sur l'instance : ne s'en servir que sur demande explicite de l'utilisateur.

| Intention | API REST | Outil MCP |
| --- | --- | --- |
| Paramètres (menu, nom, vue par défaut, couleurs, `ldap_*`) | `GET /api/parameters/admin`, `PUT /api/parameter/:nom` | `get_parameters`, `save_parameter` |
| Utilisateurs | `GET /api/users`, `POST /api/user`, `PUT` / `DELETE /api/user/:id` | `list_users`, `save_user`, `delete_user` |
| Groupes | `GET /api/groups`, `POST /api/group`, `PUT` / `DELETE /api/group/:id` | `list_groups`, `save_group`, `delete_group` |
| Appartenances | `GET /api/roles/users`, `POST /api/roles`, `DELETE /api/roles/user/:uid/group/:gid` | `list_memberships`, `set_membership` |
| ACL des vues | `GET` / `POST /api/acl`, `DELETE /api/acl/view/:vid/group/:gid` | `list_acl`, `set_view_access` |
| Liens vers les groupes GitLab ou LDAP (`?connector=ldap`) | `GET /api/group/links`, `POST /api/group/:id/links`, `DELETE /api/group/:id/links/:lid` | `list_group_links`, `add_group_link`, `delete_group_link` |
| Secrets | `GET /api/secrets`, `POST /api/secret`, `PUT` / `DELETE /api/secret/:id` | `list_secrets`, `save_secret`, `delete_secret` |
| Connecteur Git | `/api/connector/git` (`status`, `test`, `enable`, `disable`, `sync`, `conflict/:kind/:id`) | `git_connector`, `git_conflict` |
| Connecteur GitLab | `/api/connector/gitlab` (`test`, `enable`, `disable`) | `gitlab_connector` |
| Export et import d'archives | `POST /api/export`, `/api/import/preview`, `/api/import/apply` | `export_bundle`, `import_bundle` |
| Toute autre route | `/api/…` | `api_request` |

- Le **menu** est le paramètre `menu`, une liste YAML : `{name, link, icon, newtab, external}`, `{divider: true}` ou `{name, icon, subitems: [...]}`. `link` vaut `/view/<id>` pour une vue, `icon` est une classe Bootstrap Icons. `save_parameter` **remplace** la valeur : lire d'abord, modifier, renvoyer le YAML complet.
- Le groupe `1` est celui des **administrateurs**. Les ACL ne comptent que pour une vue `protected`.
- `save_user` et `save_group` avec `id` ne changent que les champs fournis ; `set_membership` et `set_view_access` n'écrivent rien si l'état demandé est déjà en place.
- `api_request` rejoue une route `/api/…` telle quelle (`method`, `path`, `query`, `body`), avec les règles de l'API décrites ci-dessous. Préférer un outil dédié quand il existe.
- La gestion des jetons API et le changement de son propre mot de passe restent réservés à une session de l'interface (`403 session_required`).

Les paramètres d'URL d'une vue (`?client=acme`) se passent en query string à l'API, et dans le champ `get` (`{"client": ["acme"]}`) aux outils MCP.

### Différences d'écriture à connaître

- **API** : `POST` sans `id` crée, avec `id` **remplace l'entité entière** (un champ absent est vidé). Lire d'abord, modifier, renvoyer tout. Les champs `json` (source) et `parameters` (source, objet, vue) sont des **chaînes** contenant du JSON : les sérialiser avant envoi. La réponse est l'ID ; `0` signifie l'échec, en général un nom déjà utilisé.
- **API** : les liens s'ajoutent un par un (`{"source_id":12,"required_source_id":7}`, `{"item_id":30,"source_id":12}`) et se retirent par `DELETE /api/source/:id/require/:sid` ou `DELETE /api/item/:id/require/:sid`.
- **MCP** : `save_*` avec `id` ne change **que les champs fournis**. `config` (source) et `layout` (vue) se passent en objets JSON. `requires` / `sources` **remplacent** la liste de liens existante.
- Les noms sont **uniques par type**. Un `id` est un entier ; les compteurs sont indépendants par type (`source 12` et `item 12` coexistent).

## Méthode recommandée

1. `whoami` / `GET /api/auth/isadmin` : vérifier qu'on est administrateur et que le jeton permet l'écriture.
2. Lister l'existant pour réutiliser une source plutôt que la dupliquer, et choisir des noms libres.
3. Écrire la source, puis la **vérifier** avec le diagnostic (`debug`) avant d'aller plus loin.
4. Écrire l'objet en le liant à ses sources, puis vérifier le contexte reçu par le template (`get_item_data`).
5. Écrire la vue qui place l'objet.
6. Avant de modifier une entité existante, toujours la relire : elle peut avoir changé dans l'interface.

## Sources

La définition d'une source (champ `json` de l'API, `config` du MCP) :

| Champ | Rôle |
| --- | --- |
| `src` | Où chercher : `url`, `file`, `database`, `text`. (`execute`, commande shell, est retiré de l'interface : ne pas s'en servir.) |
| `type` | Comment décoder. Pour `url`/`file`/`text` : `json`, `yml`, `xml`, `hcl`, `csv`, `text`. Pour `database` : `sqlite`, `postgres`, `mysql`. |
| `path` | URL, chemin de fichier, ou chaîne de connexion (`database`). Inutilisé si `src` vaut `text`. |
| `query` | Le contenu brut si `src` vaut `text`, la requête SQL si `src` vaut `database`. Vide sinon. |
| `loop` | Vide, ou un chemin de données à itérer (voir *Boucles*). |
| `parameters` | Options par type. Seul `parameters.url` existe. |
| `getDefaults` | Valeurs par défaut des variables `get.*` pour l'aperçu de l'éditeur (ignorées par le serveur). |
| `getRules` | Facultatif. Règles de contrôle des variables `get.*`, appliquées par le serveur avant le rendu (voir *Sécuriser les variables `get`*). |
| `getStrict` | Facultatif. `true` : la source ne reçoit que les variables déclarées dans `getRules`. |

`parameters.url` : `method` (`GET`/`POST`), `data` (corps pour POST), `headers` (liste de `{key, value}`), `authentication` (`{enabled, user, password}`, Basic), `skipverify` (ignore le certificat TLS), `proxy`, `aws_auth` (`{enabled, access_key, secret_key, region, service}`, signature AWS v4).

Chaînes de connexion (`path` d'une source `database`) :

- `sqlite` : chemin du fichier, ex. `data/app.sqlite`
- `mysql` : `user:pass@tcp(host:3306)/dbname`
- `postgres` : `user=u password=p dbname=d sslmode=disable host=h port=5432`

Exemple :

```json
{
  "src": "url",
  "type": "json",
  "path": "https://calendrier.api.gouv.fr/jours-feries/metropole.json",
  "loop": "",
  "query": "",
  "parameters": {
    "url": {
      "method": "GET",
      "headers": [],
      "data": "",
      "authentication": { "enabled": false, "user": "", "password": "" },
      "skipverify": false,
      "proxy": ""
    }
  }
}
```

### Templating côté serveur (Gonja, compatible Jinja)

Toutes les chaînes de la définition sont rendues avant récupération : `path`, `query`, en-têtes, corps POST…

| Variable | Exemple | Portée |
| --- | --- | --- |
| `sn.<nom>` | `{{ sn.ma_source.foo }}` | valeur d'une source **déclarée dans `requires`** |
| `sid.s<id>` | `{{ sid.s12.foo }}` | idem, par ID ; insensible aux renommages |
| `get.<nom>` | `{{ get.client[0] }}` | paramètres d'URL de la vue ; c'est un **tableau** (`| d(…)` pour une valeur par défaut) |
| `item` | `{{ item }}` | l'élément courant, dans une boucle uniquement |
| `secret.<nom>` | `{{ secret.mon_token | secret }}` | sources **seulement** ; le filtre `secret` déchiffre côté serveur |
| filtre `param` | `{{ get.nom[0] | param }}` | requête d'une source `database` **seulement** ; lie la valeur au lieu de l'insérer |

Une source ne voit que les sources listées dans ses `requires` (et leurs propres dépendances, chargées avant). Pas de dépendance circulaire : l'arête serait ignorée.

### Sécuriser les variables `get`

Une valeur `get.*` vient de l'URL : n'importe quel visiteur de la vue la choisit. Insérée telle quelle, elle peut changer le sens d'une requête SQL, d'une URL ou d'un chemin de fichier. Deux protections existent, facultatives et cumulables ; **les utiliser dans toute nouvelle source qui consomme `get.*`**.

**1. `getRules` : contrôler la valeur avant le rendu.** Une valeur qui ne respecte pas sa règle fait échouer la source (`get.page: expected an integer` dans `/debug`), sans rien exécuter.

```json
{
  "src": "database", "type": "postgres", "path": "…",
  "query": "SELECT * FROM commandes WHERE client = {{ get.client[0] | param }} ORDER BY {{ get.tri | first | d('date', true) }} LIMIT {{ get.page | first | d('20', true) }}",
  "getRules": {
    "client": { "type": "string", "required": true, "maxLength": 50 },
    "tri":    { "type": "enum", "values": ["date", "montant"] },
    "page":   { "type": "int", "min": 1, "max": 200 }
  },
  "getStrict": true
}
```

| Type | Contraintes | Valeur acceptée |
| --- | --- | --- |
| `string` (défaut) | `minLength`, `maxLength`, `pattern` | texte ; `pattern` est une expression régulière (RE2) qui doit couvrir **toute** la valeur |
| `int` | `min`, `max` | entier, réécrit sous forme canonique (`007` → `7`) |
| `number` | `min`, `max` | nombre décimal fini |
| `bool` | — | `true`, `false`, `1` ou `0` |
| `enum` | `values` (obligatoire) | une des valeurs listées, à l'identique |

- `required: true` refuse l'absence ; sinon une variable absente ou vide n'est pas contrôlée : prévoir une valeur par défaut avec `{{ get.page | first | d('20', true) }}` (`get.page[0]` échoue quand la variable est absente de l'URL).
- Une variable déclarée n'accepte qu'**une** valeur : `?x=1&x=2` est refusé. Elle reste un tableau : `{{ get.x[0] }}`.
- Une variable sans règle passe telle quelle, sauf avec `"getStrict": true`, qui masque à la source toute variable non déclarée.
- Une règle mal formée (type inconnu, motif invalide, `enum` sans `values`) fait échouer la source.
- Les règles sont propres à la source : les autres sources de la vue et le template de l'objet reçoivent toujours les paramètres d'origine.

**2. `| param` : lier la valeur à la requête SQL.** Dans la `query` d'une source `database`, `{{ valeur | param }}` écrit un marqueur (`?`, ou `$1` pour postgres) et transmet la valeur à part : elle ne peut plus être interprétée comme du SQL. C'est la protection à utiliser pour du texte libre, qu'aucune règle ne peut rendre inoffensif (`O'Brien` est un nom légitime).

- **Sans guillemets autour** : `WHERE nom = {{ get.nom[0] | param }}`, pas `'{{ … | param }}'`.
- Fonctionne avec toute valeur, pas seulement `get` : `{{ item.id | param }}`, `{{ sn.autre.code | param }}`.
- Le type est conservé : les valeurs `get` sont des chaînes, écrire `{{ get.page[0] | int | param }}` pour lier un entier (`LIMIT`, comparaison numérique).
- Recherche partielle : `LIKE {{ ('%' ~ get.q[0] ~ '%') | param }}`.
- Une liste donne un marqueur par élément : `WHERE id IN ({{ get.ids | param }})`. Une liste vide est refusée.
- Un marqueur ne remplace qu'une **valeur**. Pour un nom de colonne ou de table (`ORDER BY`), insérer la variable directement et la contraindre par une règle `enum`.
- Hors de la requête d'une source `database`, `param` fait échouer la source.

### Boucles

`loop` est un **chemin de données** (syntaxe GJSON, des points), pas une expression rendue ; les accolades sont tolérées et retirées :

```json
{ "src": "url", "type": "json", "loop": "{{ sn.liste_sites.sites }}", "path": "{{ item }}", "query": "" }
```

Pour chaque élément, la définition est rendue avec `item` = l'élément, puis récupérée. Le résultat est un tableau (cible tableau) ou un objet aux mêmes clés (cible objet). Les itérations tournent en parallèle (10 au plus) ; une itération en échec vaut `null` sans faire tomber la source.

### Diagnostic

`GET /api/data/source/:id/debug` (MCP : `get_source_data` avec `debug: true`) renvoie `{"value": …, "sources": [...]}` avec, pour chaque source chargée, son statut, sa durée et la raison d'un échec. C'est le premier réflexe après chaque écriture de source.

## Secrets : jamais en clair

Ne jamais écrire une valeur sensible (mot de passe, jeton, clé d'API) dans une source, un template ou une vue. Elle va dans un **secret**, chiffré par le serveur :

1. De préférence, demander à l'utilisateur de créer le secret dans l'interface : **Paramètres → Secrets**, un nom et la valeur. L'onglet n'existe que si la clé d'instance est configurée. S'il donne lui-même la valeur et demande de l'enregistrer, `save_secret` (`POST /api/secret` avec `{name, secret}`) le fait ; ne jamais inventer une valeur, ni la répéter dans une réponse.
2. Le référencer **par son nom** dans la définition d'une source : `{{ secret.mon_token | secret }}`, par exemple dans un en-tête `Authorization` ou une chaîne de connexion.
3. Sans le secret, la source échoue (valeur vide ou erreur de déchiffrement), ce que montre le diagnostic.

Un secret dans un template d'objet ne donnerait que la valeur chiffrée : les secrets ne servent que dans une source.

## Objets

Un objet a un `template`, un `javascript`, des `parameters` et des **sources liées**.

- Le template est rendu **dans le navigateur** par **Nunjucks** (pas Gonja). Son contexte est exactement ce que renvoie `GET /api/data/item/:id` : `sn`, `sid` et `get`.
- Filtres en plus des standards Nunjucks (`default`, `dump`, `join`, `length`…) : `find(tableau, "chemin.cle", valeur)`, `fromjson`, `date(format_sortie, format_entree)` (moment.js), `setAttribute(cle, valeur)`, `split(separateur)`.
- Bootstrap 5, Bootstrap Icons, DataTables (`datatables.net-bs5`), Mermaid (`<pre class="mermaid">`) et Vue Flow sont déjà chargés : s'en servir plutôt qu'importer une bibliothèque.
- Le JavaScript est exécuté après le rendu du template, dans une fonction isolée (ex. initialiser un DataTable).
- `parameters` : laisser `""` pour un objet écrit à la main. Un JSON `{"mode":"visual","templateKey":…}` en fait un **template visuel** dont le template et le JavaScript sont recompilés depuis le catalogue de l'interface : modifier leur template par l'API n'a aucun effet visible.
- **Sans sources liées, l'objet ne reçoit aucune donnée.**

Exemple de template :

```html
<table class="table table-sm">
  {% for date, nom in sn.jours_feries %}
  <tr><td>{{ date | date("DD/MM/YYYY", "YYYY-MM-DD") }}</td><td>{{ nom }}</td></tr>
  {% endfor %}
</table>
```

## Vues

La mise en page (champ `parameters` de l'API, `layout` du MCP) est une grille GridStack de 12 colonnes, **version 2** :

```json
{
  "version": 2,
  "float": false,
  "items": [
    { "x": 0, "y": 0, "w": 12, "h": 6, "id": "w_0", "title": "Jours fériés", "itemid": 30, "autoResize": true }
  ]
}
```

| Champ du widget | Rôle |
| --- | --- |
| `x`, `y` | position (colonne 0–11, ligne) |
| `w`, `h` | largeur en colonnes (1–12), hauteur en cellules de 70 px |
| `id` | identifiant de widget unique dans la vue : `w_0`, `w_1`, … |
| `title` | en-tête de la carte (HTML accepté) ; `""` pour aucun |
| `itemid` | **ID numérique** de l'objet affiché |
| `autoResize` | `true` : la hauteur s'ajuste au contenu |

`float: false` fait remonter les widgets. Éviter les chevauchements : poser les widgets ligne par ligne en sommant `w` jusqu'à 12. L'ancienne version 1 (un tableau par ligne) est encore lue ; écrire en version 2.

`protected: true` réserve la vue aux groupes autorisés par les ACL (`POST /api/acl` avec `{"view": <id>, "gid": <id>}`). Les administrateurs voient tout ; une vue non protégée est visible de tout utilisateur authentifié.

## Vérifications avant de rendre la main

- Chaque source écrite passe le diagnostic sans échec.
- Chaque objet a ses sources liées et `get_item_data` montre les données attendues.
- Chaque `itemid` de vue pointe vers un objet existant, sans chevauchement de widgets.
- Aucune valeur sensible en clair ; les secrets manquants sont signalés à l'utilisateur.
- Si le connecteur Git est actif, toute écriture est poussée dans le dépôt miroir quelques secondes plus tard.
