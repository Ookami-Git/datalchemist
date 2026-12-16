import test from 'node:test';
import assert from 'node:assert/strict';

import { carryTemplateConfig, isTemplateConfigCustomized } from './templateConfig.js';

const previous = {
  defaults: { title: '', items: '', accent: 'info', pageLength: 10 },
  fields: [
    { key: 'title', type: 'text' },
    { key: 'items', type: 'data-path' },
    { key: 'accent', type: 'color' },
    { key: 'pageLength', type: 'number' },
  ],
};

const next = {
  defaults: { title: 'Sans titre', items: '', accent: 'success', dateField: '' },
  fields: [
    { key: 'title', type: 'text' },
    { key: 'items', type: 'data-path' },
    { key: 'accent', type: 'select' },
    { key: 'dateField', type: 'object-key' },
  ],
};

test('carryTemplateConfig keeps settings shared by both templates', () => {
  const config = carryTemplateConfig(previous, { title: 'Ventes', items: 'data.rows', accent: 'danger', pageLength: 25 }, next);

  assert.deepEqual(config, {
    title: 'Ventes',
    items: 'data.rows',
    // Même clé mais autre type de champ : la valeur n'est pas reprise.
    accent: 'success',
    dateField: '',
  });
});

test('carryTemplateConfig falls back to the defaults of the new template', () => {
  assert.deepEqual(carryTemplateConfig(null, { title: 'Ventes' }, next), next.defaults);
  assert.deepEqual(carryTemplateConfig(previous, null, next), next.defaults);
  assert.deepEqual(carryTemplateConfig(previous, {}, next), next.defaults);
});

test('isTemplateConfigCustomized compares with the template defaults', () => {
  assert.equal(isTemplateConfigCustomized(previous, { ...previous.defaults }), false);
  assert.equal(isTemplateConfigCustomized(previous, {}), false);
  assert.equal(isTemplateConfigCustomized(previous, { ...previous.defaults, title: 'Ventes' }), true);
  assert.equal(isTemplateConfigCustomized(null, { title: 'Ventes' }), false);
});
