// Sections de l'administration : icône, couleur (composantes « R, G, B ») et
// libellé. La même couleur sert au menu et au bandeau de la page.
export const SECTIONS = {
    global: { icon: 'bi bi-sliders', color: '59, 130, 246', labelKey: 'admin.global.header' },
    navbar: { icon: 'bi bi-layout-sidebar-inset', color: '139, 92, 246', labelKey: 'admin.navbar.header' },
    users: { icon: 'bi bi-people-fill', color: '14, 165, 233', labelKey: 'admin.users.header' },
    groups: { icon: 'bi bi-collection-fill', color: '16, 185, 129', labelKey: 'admin.groups.header' },
    acl: { icon: 'bi bi-shield-lock-fill', color: '245, 158, 11', labelKey: 'admin.acl.header' },
    apitokens: { icon: 'bi bi-key-fill', color: '236, 72, 153', labelKey: 'apitokens.header' },
    connectors: { icon: 'bi bi-plug-fill', color: '20, 184, 166', labelKey: 'admin.connectors.header' },
};

// Le menu est classé par domaine : réglages de l'instance, gestion des accès,
// liaisons avec l'extérieur.
export const SECTION_GROUPS = [
    { labelKey: 'admin.nav.instance', pages: ['global', 'navbar'] },
    { labelKey: 'admin.nav.access', pages: ['users', 'groups', 'acl', 'apitokens'] },
    { labelKey: 'admin.nav.integrations', pages: ['connectors'] },
];
