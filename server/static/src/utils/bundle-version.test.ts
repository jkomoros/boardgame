import { test } from 'node:test';
import assert from 'node:assert/strict';
import { bundleStateVersion } from './bundle-version.ts';

test('a bundle is identified by the version its move produced, not the head in Game.Version', () => {
  const head = 7;
  const versions = [4, 5].map(version => bundleStateVersion({
    move: { Version: version }, game: { Version: head },
  }));
  assert.deepEqual(versions, [4, 5]);
});

test('a bundle without a move falls back to the game version', () => {
  assert.equal(bundleStateVersion({ move: null, game: { Version: 7 } }), 7);
});

test('version zero from a move is not mistaken for a missing version', () => {
  assert.equal(bundleStateVersion({ move: { Version: 0 }, game: { Version: 7 } }), 0);
});
