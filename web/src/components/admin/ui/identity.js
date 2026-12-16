// Repères visuels déduits d'un nom : une teinte stable et des initiales.

// hueOf renvoie une teinte (0-359) stable pour un texte donné : le même nom
// garde la même couleur d'une page à l'autre.
export function hueOf(text) {
    let hash = 0;
    for (const char of `${text ?? ''}`) {
        hash = (hash * 31 + char.codePointAt(0)) % 360;
    }
    return hash;
}

// initialsOf donne une ou deux lettres : « alice.martin » → « AM ».
export function initialsOf(name) {
    const parts = `${name ?? ''}`.split(/[\s._@-]+/).filter(Boolean);
    if (parts.length === 0) {
        return '?';
    }
    const letters = parts.length === 1 ? parts[0].slice(0, 2) : parts[0][0] + parts[1][0];
    return letters.toUpperCase();
}
