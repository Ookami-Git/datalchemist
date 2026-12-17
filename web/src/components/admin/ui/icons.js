// Catalogue des icônes proposées par le sélecteur : Bootstrap Icons et
// Font Awesome Free, les deux polices chargées par l'application (App.vue).

const FA_STYLES = { s: 'solid', r: 'regular', b: 'brands' };

/**
 * Réunit les deux polices en une seule liste.
 *
 * @param {Record<string, number>} bootstrap contenu de bootstrap-icons.json (nom -> point de code)
 * @param {Array<[string, string, string]>} fontAwesome entrées de fa-icons.json (nom, styles, mots-clés)
 * @returns {Array<{ cls: string, name: string, set: 'bi' | 'fa', text: string }>}
 */
export function buildCatalog(bootstrap, fontAwesome) {
    const catalog = Object.keys(bootstrap).map((name) => ({
        cls: `bi bi-${name}`,
        name,
        set: 'bi',
        text: name.replaceAll('-', ' '),
    }));
    for (const [name, styles, terms] of fontAwesome) {
        for (const letter of styles) {
            const style = FA_STYLES[letter];
            if (!style) continue;
            catalog.push({
                cls: `fa-${style} fa-${name}`,
                name,
                set: 'fa',
                text: `${name.replaceAll('-', ' ')} ${terms} ${style}`,
            });
        }
    }
    return catalog;
}

/**
 * Filtre le catalogue : chaque mot saisi doit se retrouver dans le nom ou les
 * mots-clés de l'icône. Les icônes dont le nom même correspond passent devant.
 *
 * @param {ReturnType<typeof buildCatalog>} catalog
 * @param {string} query
 * @param {'all' | 'bi' | 'fa'} set
 */
export function searchIcons(catalog, query, set = 'all') {
    const pool = set === 'all' ? catalog : catalog.filter((icon) => icon.set === set);
    const words = String(query || '').toLowerCase().replaceAll('-', ' ').split(/\s+/).filter(Boolean);
    if (!words.length) return pool;

    const ranked = [];
    for (const icon of pool) {
        if (!words.every((word) => icon.text.includes(word))) continue;
        const name = icon.name.replaceAll('-', ' ');
        const joined = words.join(' ');
        let rank = 3;
        if (name === joined) rank = 0;
        else if (name.startsWith(joined)) rank = 1;
        else if (words.every((word) => name.includes(word))) rank = 2;
        ranked.push({ icon, rank });
    }
    // Le tri est stable : à rang égal, l'ordre du catalogue est conservé.
    return ranked.sort((a, b) => a.rank - b.rank).map(({ icon }) => icon);
}
