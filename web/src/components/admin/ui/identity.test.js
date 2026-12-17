import test from 'node:test';
import assert from 'node:assert/strict';
import { hueOf, initialsOf } from './identity.js';

test('hueOf is stable and stays within the colour wheel', () => {
    assert.equal(hueOf('finance'), hueOf('finance'));
    for (const name of ['', 'a', 'finance', 'équipe données', null, undefined]) {
        const hue = hueOf(name);
        assert.ok(hue >= 0 && hue < 360, `hue ${hue} for ${name}`);
    }
});

test('initialsOf takes two letters from the name', () => {
    assert.equal(initialsOf('alice.martin'), 'AM');
    assert.equal(initialsOf('admin'), 'AD');
    assert.equal(initialsOf('reporting-bot'), 'RB');
    assert.equal(initialsOf('x'), 'X');
    assert.equal(initialsOf(''), '?');
    assert.equal(initialsOf(null), '?');
});
