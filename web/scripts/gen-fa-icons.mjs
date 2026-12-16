// Génère src/components/admin/ui/fa-icons.json : la liste compacte des icônes
// Font Awesome Free, pour le sélecteur d'icônes de l'administration.
//
// Les métadonnées du paquet pèsent près de 5 Mo (tracés SVG compris) : on n'en
// garde que le nom, les styles disponibles et les mots-clés de recherche.
// À relancer après une montée de version du paquet : pnpm icons:gen
import { readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
const pkg = `${root}node_modules/@fortawesome/fontawesome-free`;
const families = JSON.parse(readFileSync(`${pkg}/metadata/icon-families.json`, 'utf8'));
const { version } = JSON.parse(readFileSync(`${pkg}/package.json`, 'utf8'));

// Une lettre par style : s = solid, r = regular, b = brands.
const LETTERS = { solid: 's', regular: 'r', brands: 'b' };

const icons = Object.keys(families).sort().map((name) => {
    const icon = families[name];
    const styles = (icon.familyStylesByLicense?.free || [])
        .map(({ style }) => LETTERS[style])
        .filter(Boolean)
        .join('');
    const terms = [...new Set([icon.label, ...(icon.search?.terms || [])]
        .map((term) => String(term).toLowerCase().trim())
        .filter((term) => term && term !== name))].join(' ');
    return [name, styles, terms];
}).filter(([, styles]) => styles);

const target = `${root}src/components/admin/ui/fa-icons.json`;
writeFileSync(target, `${JSON.stringify({ version, icons })}\n`);
console.log(`${icons.length} icônes Font Awesome ${version} -> ${target}`);
