// Conversions entre les deux mises en page d'une vue : la grille libre
// (version 2, un objet = une case positionnée) et les rangées (version 1,
// une liste de rangées de 12 colonnes).

const COLUMNS = 12;

/** Grille -> rangées : un objet par position, regroupé par ligne de départ. */
export function gridToRows(grid) {
  if (!grid || !Array.isArray(grid.items)) return { version: 1, items: [] };

  const byLine = new Map();
  [...grid.items]
    .sort((a, b) => (a.y || 0) - (b.y || 0) || (a.x || 0) - (b.x || 0))
    .forEach((item) => {
      const line = item.y || 0;
      if (!byLine.has(line)) byLine.set(line, []);
      byLine.get(line).push({
        title: item.title || '',
        size: Math.max(1, Math.min(COLUMNS, item.w || 2)),
        itemid: item.itemid ?? null
      });
    });

  return { version: 1, items: [...byLine.values()] };
}

/** Rangées -> grille : chaque rangée devient une ligne de cases contiguës. */
export function rowsToGrid(rows) {
  const items = [];
  let id = 0;

  (Array.isArray(rows?.items) ? rows.items : []).forEach((row, rowIndex) => {
    let x = 0;
    (Array.isArray(row) ? row : []).forEach((item) => {
      const w = item.size || 2;
      items.push({
        x,
        // Une rangée fait 6 cases de haut : on les empile sans chevauchement.
        y: rowIndex * 6,
        w,
        h: 6,
        id: `w_${id++}`,
        title: item.title || '',
        itemid: item.itemid ?? null,
        autoResize: true
      });
      x += w;
    });
  });

  return { version: 2, float: false, items };
}
