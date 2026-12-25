/**
 * `src/solid/` turns any closed convex surface into DOM and must not know what
 * the solid is. This pins the half of that which can be checked mechanically:
 * no PRODUCTION module here imports a module whose filename names a die.
 *
 * Tests are exempt on purpose — they use `dieGeometry` as a fixture solid.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { basename } from 'node:path';
import { fileURLToPath } from 'node:url';

const SOLID_DIR = fileURLToPath(new URL('.', import.meta.url));

/** `die` or `dice` as a whole word of a kebab/dot/underscore file name. */
const NAMES_A_DIE = /(^|[-_.])(die|dice)([-_.]|$)/i;

/** Every module specifier a source file imports, re-exports or `import()`s. */
export function importedSpecifiers(source: string): string[] {
  const specifiers: string[] = [];
  const patterns = [
    /\b(?:import|export)\b[^'"`;]*?\bfrom\s*['"]([^'"]+)['"]/g,
    /\bimport\s*['"]([^'"]+)['"]/g,
    /\bimport\s*\(\s*['"]([^'"]+)['"]/g,
  ];
  for (const pattern of patterns) {
    for (const match of source.matchAll(pattern)) specifiers.push(match[1]!);
  }
  return specifiers;
}

function namesADie(specifier: string): boolean {
  return NAMES_A_DIE.test(basename(specifier));
}

test('the detector recognizes die-named modules in every import form', () => {
  const source = [
    "import { vec3 } from '../motion/die-geometry.ts';",
    "import type {\n  Quat,\n} from '../motion/dice-sim.ts';",
    "export { add } from './die.ts';",
    "import '../components/boardgame-die.ts';",
    "const lazy = import('../motion/dice-roll.js');",
    "import { cross } from './vec3.ts';",
    "import { remedies } from './remedies.ts';",
    "import { audience } from './audience.ts';",
  ].join('\n');
  assert.deepEqual(importedSpecifiers(source).filter(namesADie).sort(), [
    '../components/boardgame-die.ts',
    '../motion/dice-roll.js',
    '../motion/dice-sim.ts',
    '../motion/die-geometry.ts',
    './die.ts',
  ]);
});

test('no production module in src/solid imports a module named for a die', () => {
  const production = readdirSync(SOLID_DIR, { recursive: true, encoding: 'utf8' })
    .filter(file => file.endsWith('.ts') && !file.endsWith('.test.ts'));
  assert.ok(production.includes('vec3.ts'), 'expected to scan src/solid production modules');
  const offences = production.flatMap(file => (
    importedSpecifiers(readFileSync(`${SOLID_DIR}/${file}`, 'utf8'))
      .filter(namesADie)
      .map(specifier => `${file} imports ${specifier}`)
  ));
  assert.deepEqual(offences, []);
});
