import test from 'node:test';
import assert from 'node:assert/strict';

import { cleanHeaders, normalizeUrlParameters } from './urlSource.js';

test('normalizeUrlParameters fills every missing field', () => {
  assert.deepEqual(normalizeUrlParameters(undefined), {
    method: 'GET',
    headers: [],
    data: '',
    authentication: { enabled: false, user: '', password: '' },
    skipverify: false,
    proxy: '',
    aws_auth: { enabled: false, access_key: '', secret_key: '', region: '', service: '' },
  });
});

test('normalizeUrlParameters keeps existing values', () => {
  const url = normalizeUrlParameters({
    method: 'POST',
    headers: [{ key: 'Accept', value: 'application/json' }],
    aws_auth: { enabled: true, region: 'eu-west-3' },
  });

  assert.equal(url.method, 'POST');
  assert.deepEqual(url.headers, [{ key: 'Accept', value: 'application/json' }]);
  assert.equal(url.aws_auth.enabled, true);
  assert.equal(url.aws_auth.region, 'eu-west-3');
  assert.equal(url.aws_auth.service, '');
});

test('normalizeUrlParameters is stable on an already complete value', () => {
  const once = normalizeUrlParameters({ method: 'POST', proxy: 'http://proxy:3128' });
  assert.equal(JSON.stringify(normalizeUrlParameters(once)), JSON.stringify(once));
});

test('normalizeUrlParameters replaces invalid headers', () => {
  assert.deepEqual(normalizeUrlParameters({ headers: 'nope' }).headers, []);
  assert.deepEqual(normalizeUrlParameters({ headers: [null, { key: 'A' }] }).headers, [{ key: 'A', value: '' }]);
});

test('cleanHeaders drops rows without a name and trims names', () => {
  assert.deepEqual(
    cleanHeaders([
      { key: ' Accept ', value: 'application/json' },
      { key: '', value: 'orphan' },
      { key: '   ', value: '' },
      { key: 'X-Empty', value: '' },
    ]),
    [
      { key: 'Accept', value: 'application/json' },
      { key: 'X-Empty', value: '' },
    ]
  );
  assert.deepEqual(cleanHeaders(undefined), []);
});
