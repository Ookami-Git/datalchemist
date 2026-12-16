import test from 'node:test';
import assert from 'node:assert/strict';

import { gridToRows, rowsToGrid } from './viewLayout.js';

test('gridToRows groups by line and orders each row from left to right', () => {
  const rows = gridToRows({
    version: 2,
    items: [
      { x: 6, y: 0, w: 6, h: 4, id: 'w_1', title: 'B', itemid: 2 },
      { x: 0, y: 4, w: 12, h: 4, id: 'w_2', title: 'C', itemid: 3 },
      { x: 0, y: 0, w: 6, h: 4, id: 'w_0', title: 'A', itemid: 1 },
    ],
  });

  assert.deepEqual(rows, {
    version: 1,
    items: [
      [{ title: 'A', size: 6, itemid: 1 }, { title: 'B', size: 6, itemid: 2 }],
      [{ title: 'C', size: 12, itemid: 3 }],
    ],
  });
});

test('gridToRows tolerates an empty or missing grid', () => {
  assert.deepEqual(gridToRows(null), { version: 1, items: [] });
  assert.deepEqual(gridToRows({ version: 2, items: [] }), { version: 1, items: [] });
});

test('rowsToGrid lays rows out without overlap', () => {
  const grid = rowsToGrid({
    version: 1,
    items: [
      [{ title: 'A', size: 4, itemid: 1 }, { title: null, size: 8, itemid: 2 }],
      [{ title: 'C', size: 12, itemid: null }],
    ],
  });

  assert.equal(grid.version, 2);
  assert.equal(grid.float, false);
  assert.deepEqual(
    grid.items.map(({ x, y, w, h, id, title, itemid }) => ({ x, y, w, h, id, title, itemid })),
    [
      { x: 0, y: 0, w: 4, h: 6, id: 'w_0', title: 'A', itemid: 1 },
      { x: 4, y: 0, w: 8, h: 6, id: 'w_1', title: '', itemid: 2 },
      { x: 0, y: 6, w: 12, h: 6, id: 'w_2', title: 'C', itemid: null },
    ]
  );
});

test('a rows layout survives a round trip through the grid', () => {
  const rows = {
    version: 1,
    items: [
      [{ title: 'A', size: 4, itemid: 1 }, { title: 'B', size: 8, itemid: 2 }],
      [{ title: 'C', size: 12, itemid: 3 }],
    ],
  };

  assert.deepEqual(gridToRows(rowsToGrid(rows)), rows);
});
