import test from 'node:test';
import assert from 'node:assert/strict';
import { buildCatalog, searchIcons } from './icons.js';

const catalog = buildCatalog(
    { house: 1, 'house-door': 2, 'bar-chart': 3, 'chart-house': 4 },
    [
        ['house', 'sr', 'home building'],
        ['github', 'b', 'octocat'],
        ['ghost', '', 'nothing free'],
    ],
);

test('buildCatalog gives one entry per icon and per Font Awesome style', () => {
    assert.deepEqual(catalog.map((icon) => icon.cls), [
        'bi bi-house',
        'bi bi-house-door',
        'bi bi-bar-chart',
        'bi bi-chart-house',
        'fa-solid fa-house',
        'fa-regular fa-house',
        'fa-brands fa-github',
    ]);
});

test('searchIcons returns the whole set without a query', () => {
    assert.equal(searchIcons(catalog, '').length, 7);
    assert.equal(searchIcons(catalog, '   ', 'bi').length, 4);
    assert.equal(searchIcons(catalog, null, 'fa').length, 3);
});

test('searchIcons matches every word, in names and in keywords', () => {
    assert.deepEqual(searchIcons(catalog, 'chart bar').map((icon) => icon.cls), ['bi bi-bar-chart']);
    assert.deepEqual(searchIcons(catalog, 'HOME').map((icon) => icon.cls), ['fa-solid fa-house', 'fa-regular fa-house']);
    assert.deepEqual(searchIcons(catalog, 'octocat', 'bi'), []);
});

test('searchIcons puts exact names first, then prefixes, then the rest', () => {
    assert.deepEqual(searchIcons(catalog, 'house').map((icon) => icon.cls), [
        'bi bi-house',
        'fa-solid fa-house',
        'fa-regular fa-house',
        'bi bi-house-door',
        'bi bi-chart-house',
    ]);
    assert.deepEqual(searchIcons(catalog, 'house-door').map((icon) => icon.cls), ['bi bi-house-door']);
});
