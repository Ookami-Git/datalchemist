import test from 'node:test';
import assert from 'node:assert/strict';

import {
  effectiveGetQuery,
  getRuleVariableNames,
  normalizeGetRule,
  normalizeGetRules,
  withGetRule
} from './getVariables.js';

test('effectiveGetQuery uses route query for direct item route', () => {
  assert.deepEqual(
    effectiveGetQuery({}, { getvar: 'getvalue' }),
    { getvar: 'getvalue' }
  );
});

test('effectiveGetQuery keeps explicit preview query first', () => {
  assert.deepEqual(
    effectiveGetQuery({ getvar: 'preview' }, { getvar: 'route' }),
    { getvar: 'preview' }
  );
});

test('normalizeGetRule drops rules without a known type', () => {
  assert.equal(normalizeGetRule(null), null);
  assert.equal(normalizeGetRule({}), null);
  assert.equal(normalizeGetRule({ type: '' }), null);
  assert.equal(normalizeGetRule({ type: 'uuid' }), null);
});

test('normalizeGetRule keeps only the constraints of its type', () => {
  assert.deepEqual(
    normalizeGetRule({ type: 'int', min: '1', max: '', minLength: 3, pattern: 'x', values: ['a'], required: true }),
    { type: 'int', required: true, min: 1 }
  );
  assert.deepEqual(
    normalizeGetRule({ type: 'string', min: 1, minLength: '2', maxLength: -4, pattern: '[a-z]+', required: false }),
    { type: 'string', minLength: 2, maxLength: 0, pattern: '[a-z]+' }
  );
  assert.deepEqual(normalizeGetRule({ type: 'number', min: '0.5', max: 'abc' }), { type: 'number', min: 0.5 });
  assert.deepEqual(normalizeGetRule({ type: 'int', min: 1.9 }), { type: 'int', min: 1 });
  assert.deepEqual(normalizeGetRule({ type: 'bool', min: 1 }), { type: 'bool' });
});

test('normalizeGetRule reads enum values from a list or a comma separated text', () => {
  assert.deepEqual(normalizeGetRule({ type: 'enum', values: ' nom, date ,,nom ' }), { type: 'enum', values: ['nom', 'date'] });
  assert.deepEqual(normalizeGetRule({ type: 'enum', values: ['a', '', 'b'] }), { type: 'enum', values: ['a', 'b'] });
  assert.deepEqual(normalizeGetRule({ type: 'enum' }), { type: 'enum', values: [] });
});

test('withGetRule replaces or removes a rule without mutating the input', () => {
  const rules = { page: { type: 'int' } };

  assert.deepEqual(withGetRule(rules, 'tri', { type: 'enum', values: 'a,b' }), {
    page: { type: 'int' },
    tri: { type: 'enum', values: ['a', 'b'] }
  });
  assert.deepEqual(withGetRule(rules, 'page', { type: '' }), {});
  assert.deepEqual(withGetRule(undefined, 'page', { type: 'bool' }), { page: { type: 'bool' } });
  assert.deepEqual(rules, { page: { type: 'int' } });
});

test('normalizeGetRules ignores anything that is not a rules object', () => {
  assert.deepEqual(normalizeGetRules(null), {});
  assert.deepEqual(normalizeGetRules(['page']), {});
  assert.deepEqual(normalizeGetRules({ page: 'int', tri: { type: 'bool' } }), { tri: { type: 'bool' } });
});

test('getRuleVariableNames lists detected variables and those that still have a rule', () => {
  assert.deepEqual(
    getRuleVariableNames(['page', 'client'], { ancien: { type: 'int' }, vide: {}, page: { type: 'int' } }),
    ['ancien', 'client', 'page']
  );
  assert.deepEqual(getRuleVariableNames(), []);
});
