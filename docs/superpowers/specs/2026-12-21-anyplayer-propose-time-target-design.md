# AnyPlayer: propose-time target defaulting — Design

**Date:** 2026-12-21
**Base:** `2026-11-22-legality-seam-widening-design.md` (Follow-up 1 and
alternative 8), `2026-11-22-legality-actor-paths-design.md`.
**Scope:** `moves.AnyPlayer` stops writing `TargetPlayerIndex` inside
`Legal`, and contributes its checks as catalog atoms.

## Problem

`AnyPlayer.Legal` wrote the proposer into an unset target (the
`ObserverPlayerIndex` sentinel `DefaultsForState` leaves). Legality therefore
depended on who asked first: the server computes `LegalForAnyone` as
`Legal(state, AdminPlayerIndex)` on the same instance it had just judged for
the viewer, and that admin call passed only because the viewer's call had
already filled the target in (GO-BUGS S2, reproduced by werewolf's
`scenario-timed-vote` at v11). The mutation also kept AnyPlayer's legality an
opaque framework check: a client cannot evaluate a check that rewrites the
move it is judging. So werewolf's and darwin's forms stayed server-only.

## Decision

1. **`Legal` is a pure function of (state, move, proposer).** An unset target
   names nobody, so it is illegal for every proposer, admin included.
2. **Target defaulting happens at propose time.** Core gains one optional
   interface and one helper (`proposer_defaults.go`):

   ```go
   type ProposerDefaulter interface {
       DefaultsForProposer(state ImmutableState, proposer PlayerIndex)
   }
   func ApplyProposerDefaults(move Move, state ImmutableState, proposer PlayerIndex)
   ```

   `Game.applyMove` calls it after validating the proposer and before
   `Legal`, so the move that is judged, applied and stored is the defaulted
   one. `AnyPlayer.DefaultsForProposer` fills a still-unset target from a
   concrete proposer, and never changes a target the caller chose. Admin
   acts for nobody in particular, so an admin proposal keeps the sentinel and
   is refused, as before.
3. **Everything that judges a move "as this player would propose it" applies
   the same step.** In the server: `legalMoveForm` (so the served
   `TargetPlayerIndex` default *is* the viewer, and `LegalForPlayer` and
   `LegalForAnyone` judge that one move), `previewLegalityResult`,
   `privateMoveAvailable` and the projected-choice evaluator. In
   `legal/legaltest.Walk`, too. Bots and agents propose through
   `ProposeMove`, which applies it.
4. **AnyPlayer's contribution is catalog atoms, not a residue.**
   - `legal.ProposerIsPlayerFromMove("TargetPlayerIndex")` with the
     **evaluate** admin policy (the constructor's default is bypass). Under
     evaluate, an admin passes exactly when the field names one of the game's
     players. This matches the frozen chain: an admin may act for anyone, but
     not for nobody.
   - `legal.PlayerSeatIsFilled(legal.PlayerFromMove("TargetPlayerIndex"))`,
     only in a game whose player states carry `behaviors.Seat`'s bool
     `SeatFilled` property (the property that atom reads). AnyPlayer decides
     this from its manager's example state (`MoveInfo.Manager`, a new
     accessor), because `ContributedPreconditions` takes no state.

   Both are client-evaluable. The old `anyPlayer` framework check and
   `PreconditionAnyPlayer` are removed. `AnyPlayer.Legal` takes
   `CurrentPlayer`'s shape (the other type whose atoms are catalog), and the
   seam structural test lists it as the third exemption.
   `AnyPlayer.ValidConfiguration` keeps "move, don't remove" (seam (f)):
   suppressing either atom without re-authoring it is a boot error. Two
   `PreconditionName`s name them (`PreconditionProposerIsPlayerFromMove`,
   `PreconditionPlayerBoolAt`).
5. **The frozen chain and the atoms share one implementation and one text.**
   `boardgame.LegalMovePlayerTargetCheck` and
   `boardgame.LegalMovePlayerIsProposer` (in `legal_framework.go`, the
   established shared-helper home) back both. Texts:

   | Failure | Text (frozen and plan) | Template |
   |---|---|---|
   | target < 0 | "target player must be a seated player, not a special index" | `legal.proposer_target_invalid` + `detail` |
   | target ≥ players | "target player index is out of bounds" | `legal.proposer_target_invalid` + `detail` |
   | proposer may not act for it | "you can only make this move for yourself" | `legal.proposer_not_move_player` |
   | seat empty | "that seat is not filled" | `legal.seat_not_filled` |

## `proposerIsPlayerFromMove` semantics (catalog v6 → v7)

Composing the existing atom, rather than adding an AnyPlayer-only one, is
what the seam spec's follow-up named. It needed three changes to mean what
its own doc already said ("a concrete PlayerIndex move property naming the
proposer"):

- **No `EnsureValid`.** An out-of-range target was advanced to some valid
  player, and an inactive target to the next active one. The first made
  "target 4 of 4" pass for whoever came next. The atom now names exactly the
  player the field holds.
- **A field naming no player is its own failure**
  (`legal.proposer_target_invalid` with a `detail` binding), distinct from
  "names someone else". A `Spec.Message` override still collapses both.
- **Under the evaluate admin policy an admin passes for any concrete
  player.** Before this, evaluate plus admin always failed, so no spec could
  have relied on it.

The default text of `legal.proposer_not_move_player` becomes "you can only
make this move for yourself" (was "the move's player does not match the
proposer"). Its only other user, valentine, overrides it.

A v6 client evaluator would give different verdicts for the first and third
points, so `LegalCatalogVersion` goes to 7, with no vocabulary change. The
conformance corpus pins every new branch, including an inactive target.

## Behavior changes (blast radius)

- `move.Legal(state, p)` on an AnyPlayer move whose target was never set now
  fails for a concrete `p`, where it used to pass after rewriting the target.
  Callers that judge before proposing call `boardgame.ApplyProposerDefaults`
  first. In-repo: the server, `legaltest.Walk`, and one darwin test helper
  that mirrors the server's projection. `ProposeMove` callers are unaffected.
- `AnyPlayerIndex` as a proposer is refused (it is a current-player
  wildcard, never a proposer). The frozen chain used to accept it through
  `Equivalent`.
- Frozen-chain message for an empty seat: "that seat is not filled" (was
  "your seat is not yet filled"), so frozen and plan agree byte for byte.
- A hand-written `interfaces.Seater` without a `SeatFilled` bool property
  keeps its seat check in the frozen chain only. Every Seater in both
  repositories is `behaviors.Seat`.

## Client evaluability, as delivered

- **darwin `moveSubmitFoodCard`:** every ledger entry is now catalog
  (serializable and client-evaluable by construction). Its
  `ComponentPresentAt("player.Hand", ...)` entry is still not *viewer*-
  evaluable. That is the actor-paths rule: an AnyPlayer move's `player.X`
  reads are judged across every player, and hands are hidden. Relaxing that
  rule is separate work.
- **werewolf `moveCastVote`:** AnyPlayer's two entries are client-evaluable.
  The move keeps its `LegalCustom` tail (a disjunction of conjunctions the
  catalog deliberately cannot express), so the move as a whole stays
  server-decided.

## Alternatives considered

1. **Substitute the proposer for the sentinel locally inside `Legal`,
   without writing it.** This is pure and order-independent. Rejected: no
   catalog atom can express "the sentinel means the proposer", so AnyPlayer
   would stay opaque. `Apply` would also see the sentinel for any caller
   that skipped `ProposeMove`.
2. **Default the target to the proposer in `DefaultsForState`.** It has no
   proposer.
3. **A purpose-built `anyPlayer` catalog atom** (like
   `proposerIsCurrentPlayer`, all checks in one). Rejected in favor of the
   names the seam spec chose: it would duplicate `proposerIsPlayerFromMove`
   plus `playerSeatIsFilled` and add vocabulary (still a catalog bump). It
   would also hide the seat condition inside an atom instead of leaving it
   absent from unseated games' ledgers.
4. **Thread the example state through `ContributedPreconditions`.** That
   changes an interface every framework type implements, and the
   Select*/AdminPlayer super-call chains. `MoveInfo.Manager` is one
   read-only accessor.

## Tests

- `moves/any_player_propose_test.go`: legality is independent of query
  order and `Legal` never changes the move. Plan and frozen chain both. It
  fails on the previous code. `ProposeMove` fills, records, refuses admin
  with an unset target, and never overwrites a chosen target.
- `server/api/any_player_forms_test.go`: a viewer's form serves its own
  `TargetPlayerIndex`. `LegalForAnyone` is the admin verdict on that
  proposal, re-serving is stable, and AnyPlayer's ledger entries are
  evaluable. It fails on the previous code.
- `moves/seam_equivalence_test.go` (unchanged harness) compares the frozen
  chain with the atoms across sentinel, every seat and out-of-range targets,
  and every proposer.
- GAMES `darwin/legal_client_evaluable_test.go`.
