# Stored-game revisions and migrations — Design

Date: 2026-12-25
Issue: #184 ("support a way to change shape of objects over time with something like a
Schema"). Related: #632, #263.
Status: delivery steps 1 (guard) and 2 (hooks, stamping, migrate-on-read) are built;
steps 3 to 5 are not. Revised after two adversarial reviews (one against the code and
the games repo, one on scope from a different model family). Authoring guide:
`docs/game-authoring-patterns.md`, "Change stored shape without breaking stored games".

## The problem

A game author who changes the shape of persisted data breaks every stored game of that
type, and the break is silent or late:

- `GameManager.stateFromRecord` (`game_manager.go:1183`) unmarshals the stored blob
  straight into the *current* structs. Go's JSON decoding ignores unknown keys and leaves
  absent ones zero, so a renamed or removed property is dropped and an added one is zero.
- Stored moves are re-inflated by *name* (`storage.go:53-65`); a renamed move type makes
  history unreadable.
- Stacks persist deck indexes (`stack.go:2636`), enums persist strings
  (`enum/main.go:1065`), and `MoveStorageRecord.Phase` persists an enum *int*
  (`storage.go:32`). Reordering a deck or an enum silently changes meaning.
- Durable timers persist a `StatePropertyRef` and a whole move record inside the state
  envelope (`timer.go:172`).

**This is already happening.** `sequenceforge` in the games repo changed four pile fields
into a `Board` and carries a hand-rolled legacy import inside a custom `UnmarshalJSON`
(`sequenceforge/state.go:64-111`). It works, but it is invisible to the engine, has no
version to key on (it sniffs for a missing key), cannot touch moves or timers, and every
game that needs the same thing will reinvent it.

## What #184 settled, and what it left open

Goals from the 2017 thread, all kept:

1. Effectively no overhead when unused.
2. Non-current versions need no Readers/Setters.
3. A sub-state can skip versions in which it did not change.
4. Covers gameState, playerState, dynamicComponentValues, and moves.
5. Old-version knowledge lives in one place (`versions.go`).
6. Game logic only ever sees the current shape; blobs are upgraded on load.
7. Untouched fields copy over by default.
8. "Same struct, one field reprocessed" is expressible and free when not needed.

Left open there: how to represent old versions without `_vN` structs and their
auto-readers; library move types; enums; overwrite versus new rows; a boot-time check.

## The approach

### 1. Migrate the stored JSON, not typed structs

The thread assumed every old version is a Go struct with a typed `Migrate()`. Its own
aside is the better design: *"we could allow a generic interface{} to be decoded into a
map[string]interface{} and then converted"*.

**A migration is a pure function from the stored JSON at revision N to the stored JSON at
revision N+1, run before unmarshalling into the current structs.** Old versions then need
no structs, readers or validators (goal 2); anything not mentioned passes through (goals
3, 7); reprocessing one field is an edit to one key (goal 8); a game with no migrations
pays one integer comparison per load (goal 1). The precedent is the event-sourcing
"upcaster", not database migrations: source rows are immutable and are upgraded on read.

### 2. Two hooks, not a vocabulary

A delegate opts in through one optional interface (the repo's capability pattern):

```go
// StoredRevisions is implemented by delegates whose persisted shape has changed.
type StoredRevisions interface {
    // StoredRevision is the revision this binary writes. Zero means "never changed".
    StoredRevision() int
    // MigrateState upgrades one stored state envelope by exactly one revision.
    MigrateState(from int, raw *RawState) error
    // MigrateMove upgrades one stored move by exactly one revision. It may rename it.
    MigrateMove(from int, move *RawMove) error
}
```

`RawState` exposes the envelope's game-owned parts (`Game`, `Players[i]`,
`Components[deck][i]`) as `map[string]json.RawMessage`. That is the whole author-facing
surface for the first cut. `sequenceforge` shows authors can already write this by hand;
the engine's job is to give it a version, a place to live, and coverage of moves and
timers. Convenience helpers (`Rename`, `Drop`, `Add`) are plain functions over those maps,
added when a second game needs them.

The name is "stored revision", not "schema version": `SchemaVersion` already means
something else in three wire formats (`legal_types.go:51`,
`move_choice_projection.go:16`, `boardgame-util/lib/scenario/main.go:75`).

### 3. The engine owns its own encodings

Game migrations touch **game-owned fields only**. The encodings of stacks, boards,
component IDs, `SecretMoveCount`, timers and enum values are the engine's, and games must
not learn to patch them; otherwise today's incidental JSON becomes a public API that
every future engine change has to preserve per game.

So operations that cut across engine encodings are engine-provided, envelope-level
methods on `RawState`, each of which maintains the engine's invariants:

- `RenameProperty(substate, old, new)` also rewrites `Timers[].Ref`.
- `RemapDeck(deck, mapping)` — for components added, removed or reordered — walks every
  stack and every board space, permutes `Components[deck]` and `SecretMoveCount[deck]`
  (both index-ordered: `game_manager.go:1228`, `state.go:660`), keeps sized-stack
  sentinels, requires the caller to place added components (every component must sit in
  exactly one stack: `stack_ownership.go:350`), and clears `IDsLastSeen`, whose keys
  depend on the secret salt and cannot be recomputed from the blob (`component.go:364`).
- `RenameEnumValue` covers string-encoded properties; a reordered phase enum is covered
  by a matching `RawMove.Phase` rewrite.

These are **not in the first cut**. The first cut ships the two hooks over game-owned
fields and states plainly that deck and enum-order changes are unsupported until the
engine op exists. If the engine changes its *own* encodings, it migrates them itself,
below the game's hooks, keyed on an engine revision in the same stamp.

### 4. The stamp

- The stored state envelope gains `"Revision": N`, **omitted when zero**, written only
  on the storage path (gated like `Timers` at `state.go:1216`), never in viewer JSON.
- `MoveStorageRecord` gains `Revision int` with `omitempty`. Bolt, filesystem and memory
  serialize the struct whole; mysql needs one additive column and both hand-written
  mappers (`storage/mysql/structs.go:453-476`).
- A timer's embedded move inherits the envelope's revision.
- Omit-when-zero matters: goldens compare raw state blobs and `DeepEqual` move records
  (`boardgame-util/lib/golden/main.go:219-262`, `:327`), so an unconditional key would
  break every golden in both repos. A game that never adopts this stays byte-identical.

### 5. Refuse data newer than the binary — shipped first, alone

An older binary ignores an unknown stamp and misreads the payload. So the first release
contains only: read the stamp, and fail the load with a clear error if it is higher than
`StoredRevision()`. Nothing writes a non-zero stamp yet. That release is the rollback
target every later one needs.

### 6. Every reader goes through the migration

States funnel through `stateFromRecord` and moves through `MoveStorageRecord.inflate`,
but the review found raw-blob readers that would bypass a migration:

- `TimerWakeupsFromStateStorage` (`timer.go:228`), used by mysql and the bolt/filesystem
  helper to rebuild the timer heap without inflating games. It returns the stored `Ref`,
  and `validateTimerGuard` then rejects the timer with no retry (`timer.go:776-783`): a
  renamed timer property would silently lose the timer. Fix: resolve wakeups by timer ID
  and generation, not by ref.
- The golden comparer and golden storage (`boardgame-util/lib/golden`), which diff raw
  blobs and look moves up by stored name. Goldens are test artefacts: they are
  regenerated at a revision bump, and the comparer learns to ignore the stamp.

The design doc for implementation carries this inventory as a checklist; a new raw-blob
reader is a review flag.

### 7. Never rewrite rows

Old state and move rows are migrated in memory on every read and never rewritten, which
removes the thread's overwrite/`is_master_version` question and means a bad migration is
fixed by fixing the function. Live games converge on their next move. **Finished games
never converge** and pay the transform on every historical view; that is a generic JSON
decode and re-encode and is acceptable, but it is a cost, not free. Migrations are kept
for a declared support window; an optional rewrite tool and a revision floor are later
work, as is the boot-time oldest-revision scan that only a floor needs.

### 8. Proof by frozen fixtures, not fingerprints

At each revision bump the author freezes real stored games (from the game's scenarios)
under `testdata/stored/r<N>/`. A test loads every frozen game through the current binary
and asserts it inflates, validates, and **preserves meaning**: game-specific assertions
such as "the same card still owns the same dynamic values" and "the active timer still
fires". Load errors name the game, stored revision, record kind and migration step.

The draft's `schema.lock` fingerprint and strict blob-key check are **cut**:

- A fingerprint misses a same-size deck reorder, needs a full `GameManager` to compute,
  and an `accept` command clears the failure without deciding what old rows mean.
- A key check keyed on `PropertyReader.Props()` misfires, because blobs are written by
  plain `encoding/json` over Go fields, and a custom `UnmarshalJSON` (as in
  `sequenceforge`) accepts keys the check cannot see.

Either can return later, opt-in, if fixtures leave a demonstrated gap.

## Out of scope

- Rule changes: migrations make old data readable, not old moves legal. Stored games are
  never replayed from moves; golden and scenario histories are regenerated.
- Agent state (`SaveAgentState`): owned by the agent. Noted hazard: it can embed deck
  indexes (`examples/memory/agent.go:25`), so a deck remap must also invalidate it.
- `GameStorageRecord.Variant` keys and `Agents` names: flagged, not solved here.
- Typed old-version structs; mysql table schema (already has its own migrations).

## Delivery

1. **Guard.** Read the stamp; refuse newer-than-binary; resolve timer wakeups by ID and
   generation. Writes nothing new. Independently shippable and the rollback target.
2. **Hooks.** `StoredRevisions`, `RawState`/`RawMove`, omit-when-zero stamping, mysql
   column, load-path wiring for states, moves and embedded timer moves, step-naming
   errors, golden comparer tolerance.
3. **Pilot on a real upgrade.** Move `sequenceforge`'s hand-rolled `UnmarshalJSON` import
   onto the hooks, with frozen pre-change fixtures and tests for resume, historical
   fetch, timer recovery and rollback refusal. This is the gate: if the pilot is not
   clearly simpler than what it replaces, stop and revise before going further.
4. **Engine-owned ops** (`RenameProperty`, `RemapDeck`, enum renames) and helper
   functions, each driven by a real need.
5. Later, optional: rewrite tool, revision floor, boot scan, opt-in fingerprint.

## Why this will not be regretted

- Opt-in and byte-identical for games that do not adopt it.
- No parallel type universe: no `_vN` structs, no extra auto-readers, no change to
  `PropertyReader`.
- The author-facing surface is two functions over maps; it can grow helpers without
  breaking, and it cannot freeze engine internals because games are not given them.
- Rows are immutable, so mistakes are repaired in code.
- The rollback guard exists before anything depends on it.
- It is gated on replacing a real, existing workaround rather than on a hypothetical.

## Not verified

- How long production games actually live, and whether any were lost to a past upgrade.
- How the mysql row mapper behaves when the new column is absent.
- Whether codegen silently skips exported fields of unsupported types.
- No Go was run for this design; all findings are from reading the code.

## As built (steps 1 and 2)

- The capability is `StoredRevisions`, which embeds `StoredRevisionDelegate`
  (`StoredRevision() int`). Declaring a non-zero revision without the two hooks fails
  `NewGameManager`.
- `RawState` exposes `Game`, `Players` and `Components` as `RawProperties`
  (`map[string]json.RawMessage`), plus read-only `Version()` and `NumPlayers()`. After
  each step the engine checks that the number of players and the per-deck component
  counts are unchanged.
- `RawMove` exposes `Name`, `Properties` and read-only `Version()`, `Phase()`,
  `Proposer()`.
- Failures are `*StoredRevisionError`: `ErrStoredRevisionNewer`,
  `ErrStoredRevisionInvalid`, or `ErrStoredRevisionMigrationFailed` with the failing
  step and the delegate's wrapped error. A panicking hook is reported the same way.
- MySQL: gorp cannot decode a column its struct lacks or insert one the table lacks, so
  moves use explicit column lists and the binary runs on either side of migration 0026.
- Raw readers found beyond the two in section 6: `Game.MoveRecords` (the moves package
  reads names and phases uninflated) and `Game.MoveJSONForPlayer` (the server hands it
  raw records). Both migrate.
- A timer whose property is renamed fails the load when the timer is active; an idle
  one whose property is gone is dropped.
