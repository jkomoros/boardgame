package moves

import (
	"errors"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/legal"
)

/*
ForceFinishTurn is a FixUp variant of FinishTurn that bypasses the
TurnDone() check so a server (or other AdminPlayerIndex caller) can force
the current player's turn to end even when the player hasn't satisfied the
game's normal turn-end condition.

ForceFinishTurn is only meaningful for turn-based games where
CurrentPlayerIndex returns a valid player index and the GameState
implements [interfaces.CurrentPlayerSetter]. For simultaneous-action games
(where CurrentPlayerIndex returns AnyPlayerIndex), there is no "current
player" to advance — omit ForceFinishTurn from those games' move lists.
See examples/werewolf for a companion-capable game that correctly omits it.

The motivating case is the Table+Hand companion-mode SkipTurn host action
(spec §9.3): a phone drops mid-turn with required moves still pending; the
host wants to advance past them. Vanilla FinishTurn refuses because
TurnDone() returns an error; ForceFinishTurn accepts and lets the existing
Apply() do its work — which already calls ResetForTurnEnd via
interfaces.PlayerTurnFinisher (moves/finish_turn.go:90) and advances to the
next player.

Restricting Legal() to AdminPlayerIndex-only proposers is the security
contract — regular players can't bypass turn rules. This matches the
existing precedent in moves/seat_player.go where admin-only Legal guards
are how the framework distinguishes "server-initiated" from
"player-initiated" moves.

Usage in a server-initiated move proposal:

	game.ProposeMove(forceFinishTurnMove, boardgame.AdminPlayerIndex)

When registering in a game's move list via auto config, you MUST pass
moves.WithIsFixUp(false) AND moves.WithMoveName("Force Finish Turn"):

	auto.MustConfig(
	    new(moves.ForceFinishTurn),
	    moves.WithMoveName("Force Finish Turn"),
	    moves.WithIsFixUp(false),
	)

Both options are load-bearing, and ValidConfiguration refuses to boot a
GameManager that omits either — this used to be prose only, and a game
that ignored it compiled and ran and misbehaved silently:
  - The name override is required because ForceFinishTurn embeds
    FinishTurn, and the auto-configurator's default name derivation
    yields "Finish Turn" which clashes with the parent move's
    registration.
  - WithIsFixUp(false) is required because FinishTurn (the embedded
    type) is a FixUp, and FixUp moves are auto-proposed by the
    framework's fixup pipeline. Since ForceFinishTurn.Legal returns
    nil for AdminPlayerIndex (the same identity the fixup pipeline
    proposes under), an auto-proposed ForceFinishTurn would advance
    the current player every fixup pass — i.e. infinite recursion
    in the move loop. The host-SkipTurn flow proposes it directly,
    bypassing the fixup pipeline.

boardgame:codegen
*/
type ForceFinishTurn struct {
	FinishTurn
}

// ValidConfiguration enforces the two options this move's doc comment calls
// load-bearing. Prose describing a required option is not an API; a boot error
// is. Both failure modes are silent at runtime -- the game compiles, boots, and
// then misbehaves -- so this is the only place they can be caught.
func (f *ForceFinishTurn) ValidConfiguration(exampleState boardgame.State) error {

	config := f.CustomConfiguration()

	if _, hasName := config[configPropMoveName]; !hasName {
		return errors.New("ForceFinishTurn requires moves.WithMoveName(...). It embeds " +
			"FinishTurn, so the auto-configurer's default name derivation yields " +
			"\"Finish Turn\", which collides with the parent move's own registration")
	}

	if f.IsFixUp() {
		return errors.New("ForceFinishTurn requires moves.WithIsFixUp(false). It embeds " +
			"FinishTurn, which is a FixUp, and FixUp moves are auto-proposed by the " +
			"framework's fixup pipeline under AdminPlayerIndex -- the very proposer " +
			"ForceFinishTurn.Legal accepts. Left a FixUp, it would advance the current " +
			"player on every fixup pass, i.e. infinite recursion in the move loop. " +
			"Propose it directly instead")
	}

	return f.FinishTurn.ValidConfiguration(exampleState)
}

// Legal accepts the move only in the phases it is installed for (if any) and
// only when proposed by AdminPlayerIndex. We deliberately do NOT call
// FinishTurn.Legal — that's exactly the check (TurnDone) we want to bypass —
// nor Default.Legal's move-progression check, which an ad hoc admin move is
// never part of. The phase check IS kept: a game that installs this move with
// AddForPhase(phaseNormalPlay, ...) must not let an admin "skip" a turn in the
// middle of the deal or the round cleanup.
func (f *ForceFinishTurn) Legal(state boardgame.ImmutableState, proposer boardgame.PlayerIndex) error {
	if err := f.legalInheritedPhase(state, proposer); err != nil {
		return err
	}
	if legalPlanOwnsChain(state, f.Name(), PreconditionForceFinishTurn) {
		return nil
	}
	return f.legalForceFinishTurn(state, proposer)
}

// legalInheritedPhase is the one part of Default.Legal that ForceFinishTurn
// inherits: it enters the plan exactly as Default.Legal does (for an opted-in
// move the plan, including its contributed inPhase atom, is the whole
// verdict) and otherwise runs only the phase check.
func (f *ForceFinishTurn) legalInheritedPhase(state boardgame.ImmutableState, proposer boardgame.PlayerIndex) error {
	if handled, err := f.legalPlanEntry(state, proposer); handled {
		return err
	}
	return f.legalInPhase(state)
}

// legalForceFinishTurn is ForceFinishTurn's entire legality: an admin may end
// a valid current player's turn. The frozen chain runs it directly; an
// opted-in move's plan runs it as the contributed
// PreconditionForceFinishTurn atom instead.
func (f *ForceFinishTurn) legalForceFinishTurn(state boardgame.ImmutableState, proposer boardgame.PlayerIndex) error {
	if proposer != boardgame.AdminPlayerIndex {
		return errors.New("ForceFinishTurn can only be proposed by AdminPlayerIndex")
	}
	currentPlayerIndex := state.CurrentPlayerIndex()
	if !currentPlayerIndex.Valid(state) || currentPlayerIndex < 0 {
		return errors.New("Current player is not valid")
	}
	return nil
}

// ContributedPreconditions is Default's phase check (when the move was
// installed for phases) followed by ForceFinishTurn's own check: like Legal,
// it inherits neither FinishTurn's TurnDone check nor a configured
// progression.
func (f *ForceFinishTurn) ContributedPreconditions() []legal.Spec {
	var specs []legal.Spec
	for _, spec := range f.Default.ContributedPreconditions() {
		if spec.Name == string(PreconditionInPhase) {
			specs = append(specs, spec)
		}
	}
	return append(specs, FrameworkPrecondition(PreconditionForceFinishTurn))
}

// Apply is inherited from FinishTurn — it already calls ResetForTurnEnd
// via interfaces.PlayerTurnFinisher and advances the current player via
// CurrentPlayerSetter. We deliberately do NOT override; doing so would
// risk double-invoking ResetForTurnEnd.
