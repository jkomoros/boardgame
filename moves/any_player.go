package moves

import (
	"errors"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/legal"
	"github.com/jkomoros/boardgame/moves/interfaces"
)

/*
AnyPlayer is a convenience embeddable move for moves that any seated player can
make for themselves. It is the gathering-phase equivalent of [CurrentPlayer]:
instead of checking that the proposer is the current player, it checks that the
proposer is a valid seated player making a move on their own behalf.

The target player is encoded as TargetPlayerIndex. DefaultsForState sets it to
ObserverPlayerIndex, a sentinel meaning "not chosen yet". When a concrete
player proposes the move with the target still unset, Game.ProposeMove fills
in the proposer before judging it (DefaultsForProposer), so agents and forms
work without setting TargetPlayerIndex, matching the ergonomics of
[CurrentPlayer]. Legal never fills it in: it judges exactly the move it is
given, so an unset target is illegal for every proposer, and a verdict never
depends on which proposers were asked about the same move before. Code that
judges a move on a player's behalf before proposing it calls
boardgame.ApplyProposerDefaults first, as ProposeMove does.

Legal checks that TargetPlayerIndex names one of the game's players, that the
proposer may act for it (using Equivalent, which allows AdminPlayerIndex to act
on behalf of any player), and that the target's seat is filled (if the game
uses seating). Its contribution to declarative legality is those checks as
catalog atoms, evaluable by a client:
legal.ProposerIsPlayerFromMove("TargetPlayerIndex") evaluated for admin too,
then, in a game whose players embed behaviors.Seat,
legal.PlayerSeatIsFilled(legal.PlayerFromMove("TargetPlayerIndex")).

boardgame:codegen
*/
type AnyPlayer struct {
	Default
	TargetPlayerIndex boardgame.PlayerIndex
}

// moveInputAnyPlayerBehavior is an unshadowable package-private marker used by
// auto.Config to recognize this embedded behavior.
func (a *AnyPlayer) moveInputAnyPlayerBehavior() {}

// Legal checks that the proposer is making a move for a player it may act for
// and that the player's seat is filled. It never modifies the move.
func (a *AnyPlayer) Legal(state boardgame.ImmutableState, proposer boardgame.PlayerIndex) error {
	if err := a.Default.Legal(state, proposer); err != nil {
		return err
	}
	if manager := state.Manager(); manager != nil {
		// Default.Legal already evaluated the assembled plan, including this
		// type's contributed catalog atoms. During boot probing it also
		// intentionally returns before ordinary legality. Do not run the
		// frozen imperative copy a second time in either case.
		if manager.LegalProbeActive() || manager.LegalPlanAssembled(a.Name()) {
			return nil
		}
	}
	return a.legalAnyPlayer(state, proposer)
}

// legalAnyPlayer is AnyPlayer's own legality beyond the move it embeds, for a
// move that never opted in to declarative legality. It is the imperative twin
// of the catalog atoms ContributedPreconditions returns, and reports the same
// text (moves/seam_equivalence_test.go compares them).
func (a *AnyPlayer) legalAnyPlayer(state boardgame.ImmutableState, proposer boardgame.PlayerIndex) error {
	target := a.TargetPlayerIndex

	if err := boardgame.LegalMovePlayerTargetCheck(state, target); err != nil {
		return err
	}

	if !boardgame.LegalMovePlayerIsProposer(target, proposer) {
		return errors.New(anyPlayerNotYourselfMessage)
	}

	// Target's seat must be filled (if the game uses seating)
	player := state.ImmutablePlayerStates()[target]
	if seater, ok := player.(interfaces.Seater); ok {
		if !seater.SeatIsFilled() {
			return errors.New(anyPlayerSeatNotFilledMessage)
		}
	}

	return nil
}

// The frozen chain's texts for the two failures that have a catalog
// template: the default bodies of legal.TemplateProposerNotMovePlayer and
// legal.TemplateSeatNotFilled.
const (
	anyPlayerNotYourselfMessage   = "you can only make this move for yourself"
	anyPlayerSeatNotFilledMessage = "that seat is not filled"
)

// anyPlayerTargetField is the move field AnyPlayer's atoms read.
const anyPlayerTargetField = "TargetPlayerIndex"

// ContributedPreconditions is the embedded move's contribution followed by
// AnyPlayer's own checks as catalog atoms, in the order Legal runs them:
// the proposer may act for the target player (evaluated for admin too, who
// may act for any player but not for nobody), then, if the game's players
// carry behaviors.Seat's SeatFilled flag, that player's seat is filled.
func (a *AnyPlayer) ContributedPreconditions() []legal.Spec {
	proposer := legal.ProposerIsPlayerFromMove(anyPlayerTargetField)
	proposer.AdminPolicy = boardgame.LegalAdminEvaluate
	specs := append(a.Default.ContributedPreconditions(), proposer)
	if anyPlayerGameIsSeated(a.Info().Manager()) {
		specs = append(specs, legal.PlayerSeatIsFilled(legal.PlayerFromMove(anyPlayerTargetField)))
	}
	return specs
}

// anyPlayerGameIsSeated reports whether the game's player states carry
// behaviors.Seat's canonical bool SeatFilled property, which
// legal.PlayerSeatIsFilled reads. Every interfaces.Seater in the framework is
// behaviors.Seat; a hand-written Seater without that property keeps its seat
// check in the frozen chain only.
func anyPlayerGameIsSeated(manager *boardgame.GameManager) bool {
	if manager == nil {
		return false
	}
	state := manager.ExampleState()
	if state == nil {
		return false
	}
	players := state.ImmutablePlayerStates()
	if len(players) == 0 {
		return false
	}
	propType, ok := players[0].Reader().Props()["SeatFilled"]
	return ok && propType == boardgame.TypeBool
}

// ValidConfiguration rejects suppressing one of AnyPlayer's atoms without
// re-authoring it: they can be moved behind a gate of the game's own, never
// removed (the proposer check is a security gate).
func (a *AnyPlayer) ValidConfiguration(exampleState boardgame.State) error {
	if err := a.Default.ValidConfiguration(exampleState); err != nil {
		return err
	}
	if err := requireDefiningPreconditionReauthored(a, "AnyPlayer", PreconditionProposerIsPlayerFromMove, `legal.ProposerIsPlayerFromMove("TargetPlayerIndex")`); err != nil {
		return err
	}
	return requireDefiningPreconditionReauthored(a, "AnyPlayer", PreconditionPlayerBoolAt, `legal.PlayerSeatIsFilled(legal.PlayerFromMove("TargetPlayerIndex"))`)
}

// LegalOnBehalfOf returns TargetPlayerIndex: the player this move is made
// for. It marks the move as made for its own player, so "player.X" paths
// (legal.Player()) and "player." stack paths name the proposer, or this
// player when an admin proposes on its behalf, rather than the game's current
// player. Implements boardgame.LegalOnBehalfOfer.
func (a *AnyPlayer) LegalOnBehalfOf() boardgame.PlayerIndex {
	return a.TargetPlayerIndex
}

// DefaultsForState sets TargetPlayerIndex to ObserverPlayerIndex, the
// "not chosen yet" sentinel. DefaultsForProposer fills it in at propose time.
func (a *AnyPlayer) DefaultsForState(state boardgame.ImmutableState) {
	a.TargetPlayerIndex = boardgame.ObserverPlayerIndex
}

// DefaultsForProposer fills an unset TargetPlayerIndex in with proposer, when
// proposer is a concrete player. A target the caller chose is never changed,
// and an AdminPlayerIndex proposer (who acts for nobody in particular) leaves
// it unset, so Legal refuses it. Game.ProposeMove calls this before Legal.
// Implements boardgame.ProposerDefaulter.
func (a *AnyPlayer) DefaultsForProposer(state boardgame.ImmutableState, proposer boardgame.PlayerIndex) {
	if a.TargetPlayerIndex == boardgame.ObserverPlayerIndex && proposer >= 0 {
		a.TargetPlayerIndex = proposer
	}
}

// FallbackName returns "Any Player Move"
func (a *AnyPlayer) FallbackName(m *boardgame.GameManager) string {
	return "Any Player Move"
}

// FallbackHelpText returns a description of the move.
func (a *AnyPlayer) FallbackHelpText() string {
	return "A move that any seated player can make for themselves."
}
