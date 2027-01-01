# Composing game machinery

Start with ordinary components, state, and moves. Add a shared declaration where
it removes a repeated decision; custom Go and custom renderers remain available
at each layer. These examples show how the same rules reach authoring, controls,
and executable review.

| Need | Smallest useful layer | Working example |
| --- | --- | --- |
| Pick a card or player | `moves.WithChoices`, then optional native projected-choice adapters | Darwin food cards; Werewolf votes |
| Distinguish hidden from a legitimate zero | `viewGameProp` / `viewPlayerProp` over sanitizer availability | Werewolf role and vote status |
| Compare an active card's static type | `legal.ComponentPropEquals` | Valentine Guard |
| Compare two visible cards | `legal.ComponentPropsEqual` | Memory captures |
| Repeated piles | `Board` with optional enum keys and one indexed stack-path step | Sequence Forge |
| Pay a cost or take a payout across a resource pool | Enum-keyed `Board`s, a `[]int` count vector, `Board.MoveCountsTo` / `legal.MayMoveCountsTo` | `internal/countsgame` |
| Words and covers at the same position | Rectangular board `stacks` / `componentViews` | Secret Groups |
| Place tiles in an expanding layout | Ordinary components with dynamic coordinates, game-local geometry, spatial renderer | Terrain Weave in the Games repository |
| Time a rule | Existing timer `Start` / `Cancel` inside `Apply` | Memory; Werewolf's timed variant |
| Review rules and visuals together | `scenario.Run`, golden history, viewer replay | Memory, Darwin, Werewolf, Secret Groups |
| Choose moves using only a player's information | `bots.Policy` and version-checked `bots.Play` | Tic-Tac-Toe random-empty policy |

## Declare choices once

Configure bounded choices on the authoritative move. The standard tray works
without renderer code. A custom hand can pass `projectedStackChoices` to a
component zone; a player picker can pass `projectedPlayerChoices` to a target
list. These adapters reuse the projected actions, including their inputs,
availability, and version. They do not recreate legality. See the
[native-choice tutorial](../TUTORIAL.md) and [scenario guide](scenario-replays.md).

For hidden information, use the [viewer knowledge helpers](viewer-knowledge.md).
A sanitized default is not evidence that the underlying value is known.

## Compare static component values

Selectors name a bounded component lookup, then a predicate expresses the rule:

```go
legal.ComponentPropEquals(
    legal.FirstOccupied("player.ActiveCard"), "Type", "Guard",
)
legal.ComponentPropsEqual(
    legal.FirstOccupied("game.VisibleCards"),
    legal.OccupiedOrdinal("game.VisibleCards", 1), "Type",
)
```

`FirstOccupied` and `OccupiedOrdinal` skip empty slots; `MoveIndex` uses the
move's actual slot index. Manager setup validates paths, decks, and comparable
static string/enum fields. These predicates currently evaluate on the server;
client controls receive authoritative previews. Dynamic values and branching
rules still use ordinary `LegalCustom` code.

## Collect piles without losing their meaning

A repeated collection can be a single state property:

```go
BuildPiles boardgame.Board `stack:"cards,12" board:"4" enum:"pile"`
```

The registered enum must have exactly four values. `SpaceAt` takes a positional
index; `SpaceAtKey` takes an enum key, including noncontiguous keys. Saved boards
record the enum and ordered keys so a changed key layout cannot silently
reinterpret old piles. Existing saves without key metadata remain readable.

Reusable moving moves accept paths such as `game.BuildPiles[move.TargetPile]`
or `player.DiscardPiles[move.TargetPile]`. An integer field selects a position;
an enum field selects its key. Custom moves can call `moves.ResolveStackPath`
with the same grammar. Sequence Forge's legacy decoder shows the separate
migration needed when replacing old state fields with a Board.

### Move counts between two boards

A resource pool is a Board keyed by the resource enum, on the bank and on each
player:

```go
Bank   boardgame.Board `stack:"tokens" board:"6" enum:"resource"` // game state
Tokens boardgame.Board `stack:"tokens" board:"6" enum:"resource"` // player state
```

A cost, a payout or a payment is then a count vector: a plain `[]int` with one
entry per space, in the board's own order. Keep it on the component as one
property instead of one int field per resource, and build it by key:

```go
type cardValues struct {
	base.ComponentValues
	Gain []int `enum:"resource"`
}

Gain: enum.MustCounts(resourceEnum, map[enum.EnumKey]int{resourceIron: 2, resourceRope: 1}),
```

The `enum` tag makes a component whose vector has the wrong number of entries
a boot error that names the component. `Board.MoveCountsTo` moves the whole
vector as one all-or-nothing transfer, and `MayMoveCountsTo` asks whether it
would succeed:

```go
func (m *movePay) Apply(state boardgame.State) error {
	return player.Tokens.MoveCountsTo(game.Bank, player.payment(card))
}
```

So "can the player afford it" is not a second function that can drift from
the payment: `Legal` asks whether the payment vector may move and `Apply`
moves the same vector. Wildcards and discounts are ordinary game code that
computes that vector. When the vector is read straight off a component, the
check is declarative:

```go
legal.MayMoveCountsTo("game.Bank", "player.Tokens", legal.FirstOccupied("game.ActiveCard").Prop("Gain"))
```

A failure names the space that is short (`boardgame.BoardSpaceError`, and the
`{space}` binding of the legal failure). Four things to know:

- Position in the vector is position in the enum's `Values` order, which is
  the key itself only for an ordinary `iota` enum. `enum.Counts` is right for
  any enum; `vector[key]` is not.
- Both boards must be keyed by the same enum and the vector must have one
  entry per space. Two different enums of the same size are refused by the
  boards, but a bare `[]int` does not say which enum it was built for.
- Keep vectors on components, or compute them. A vector saved in game state
  has no record of its keys, unlike a Board, so a later change to the enum
  would silently reinterpret it.
- A cap across the whole pool ("at most ten tokens in all") is not part of
  the move. Write it as a custom stack constraint on the destination board's
  spaces: constraints are checked against the transfer as a whole, so one
  space's constraint sees what the others received.

`internal/countsgame` is a complete small game using both shapes.

Presentation does not need a heterogeneous physical stack. Use rectangular
board `stacks` and matching `componentViews` to align independently sanitized
layers. Supply `labelFor` to describe all visible occupants at each position.
Secret Groups keeps Words, Key, and Revealed as separate stacks.

## Change stored shape without breaking stored games

Stored states and moves are decoded straight into your current structs. Rename
a property and every stored game silently loses it; rename a move and its
history stops loading. When games stored before a change must keep loading,
give the delegate a stored revision and teach it each step:

```go
// StoredRevision is the revision this binary stores. Add one for every
// change to what is persisted.
func (g *gameDelegate) StoredRevision() int { return 2 }

// MigrateState upgrades one stored state by exactly one revision.
func (g *gameDelegate) MigrateState(from int, raw *boardgame.RawState) error {
	switch from {
	case 0: // 0 -> 1: players' Points became Score; games gained RoundLimit.
		for _, player := range raw.Players {
			if points, ok := player["Points"]; ok {
				player["Score"] = points
				delete(player, "Points")
			}
		}
		if _, ok := raw.Game["RoundLimit"]; !ok {
			raw.Game["RoundLimit"] = json.RawMessage(`10`)
		}
	case 1: // 1 -> 2 changed only moves.
	default:
		return fmt.Errorf("no state migration from revision %d", from)
	}
	return nil
}

// MigrateMove upgrades one stored move by exactly one revision. It sees every
// stored move, including the completion moves of durable timers.
func (g *gameDelegate) MigrateMove(from int, move *boardgame.RawMove) error {
	if from == 1 && move.Name == "Take Points" { // 1 -> 2: the move was renamed.
		move.Name = "Score"
	}
	return nil
}
```

A migration edits the stored JSON of the properties you own (`raw.Game`,
`raw.Players[i]`, `raw.Components[deck][i]`, `move.Properties`) and passes
everything it does not mention through. Old revisions need no structs.

Where a change needs an encoding the engine owns, ask the engine for it. The
first such helper gathers separate `Stack` properties into one `Board`:

```go
board, err := boardgame.RawBoardFromStacks(raw.Game["PileA"], raw.Game["PileB"])
if err != nil {
	return err
}
raw.Game["Piles"] = board
delete(raw.Game, "PileA")
delete(raw.Game, "PileB")
```

It takes the stored values of growable stacks of one deck, in board order, and
refuses a `SizedStack`. A board declared with an enum takes them in the order of
the enum's values.

Everything the binary stores is stamped with `StoredRevision`. On every load an
older record is upgraded one step at a time, in memory, before your structs see
it; a record from a newer binary is refused with a
`boardgame.StoredRevisionError`, and a step that fails is named in one. Stored
rows are never rewritten: a live game converges with its next move, a finished
game is migrated on every read. So keep each step for as long as games stored
at that revision may be read, keep steps pure, and fix a wrong step by fixing
the function. A game that never declares a revision stores exactly the bytes it
always did.

Freeze real stored games (a scenario's history is one) before each bump and
test that they load through the new binary with their meaning intact. Golden
comparison ignores the stamp itself, but a bump that changes what is stored is
a real difference: regenerate goldens and scenario histories at the bump.

Not supported yet, because these cut across encodings the engine owns:

- Adding, removing or reordering a deck's components. Stacks and boards store
  deck indexes.
- Reordering or renumbering an enum that is stored as a number, including the
  phase enum, which every stored move records.
- Renaming or removing a property that holds a `Timer` which is active in a
  stored game. That load fails instead of losing the timer; removing one that
  is idle is fine.
- Rewriting the inside of an engine value (a stack, board, enum or timer).
  Move such a value between keys whole, or use an engine helper such as
  `RawBoardFromStacks`.

Migrations make old data readable. They do not make old moves legal under new
rules; stored games are never replayed from their moves.

## Exercise the same engine

Write a [scenario](scenario-replays.md) when a rule needs a reproducible sequence,
then use its history for golden replay and its viewer snapshots for visual
review. Explicit timer steps reuse the engine's durable completion path. A replay
control records an intended move; advancing a recorded step shows the next real
engine output. It is not a second implementation of the game.

[Bots](observation-bots.md) return the same ordinary creator inputs. The first
pilot demonstrates detached observations and stale-decision rejection;
cooperative callbacks are not a secure execution sandbox.
