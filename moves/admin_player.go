package moves

import (
	"errors"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/behaviors"
	"github.com/jkomoros/boardgame/legal"
)

/*
AdminPlayer is a convenience embeddable move for moves that only the game
administrator can make. It is the admin-restricted parallel of [AnyPlayer] and
[CurrentPlayer]:

  - [CurrentPlayer] — only the current player can propose
  - [AnyPlayer] — any seated player can propose (for themselves)
  - AdminPlayer — only the game admin can propose (for themselves)

The player state must embed [behaviors.GameAdministrator]. A game that
configures an AdminPlayer-based move without it fails NewGameManager with an
error naming the move: there would be no administrator for the move to check,
and an admin-only move must never quietly open to every player.

Like [AnyPlayer], the target player is encoded as TargetPlayerIndex, which
defaults to ObserverPlayerIndex as a sentinel and is filled in from the
proposer when the move is proposed (never by Legal).

boardgame:codegen
*/
type AdminPlayer struct {
	AnyPlayer
}

// Legal checks all AnyPlayer constraints (seated, proposer matches target),
// then additionally verifies that the target player is the game administrator.
func (a *AdminPlayer) Legal(state boardgame.ImmutableState, proposer boardgame.PlayerIndex) error {
	if err := a.AnyPlayer.Legal(state, proposer); err != nil {
		return err
	}
	if legalPlanOwnsChain(state, a.Name(), PreconditionAdminPlayer) {
		return nil
	}
	return a.legalAdminPlayer(state, proposer)
}

// legalAdminPlayer is AdminPlayer's own legality beyond the move it embeds. The frozen chain
// runs it after the super-call in Legal; an opted-in move's plan runs it as
// the contributed PreconditionAdminPlayer atom instead.
func (a *AdminPlayer) legalAdminPlayer(state boardgame.ImmutableState, proposer boardgame.PlayerIndex) error {
	target := a.TargetPlayerIndex
	player := state.ImmutablePlayerStates()[target]

	// PlayerIsAdmin is false for a player state without GameAdministrator.
	// ValidConfiguration refuses to boot such a game; were one reached anyway,
	// nobody is the administrator and the move is illegal, never open to all.
	if !behaviors.PlayerIsAdmin(player) {
		return errors.New("only the game administrator can make this move")
	}

	return nil
}

// ValidConfiguration checks that the player state embeds
// [behaviors.GameAdministrator], without which no player could be the
// administrator this move is restricted to.
func (a *AdminPlayer) ValidConfiguration(exampleState boardgame.State) error {
	if err := a.AnyPlayer.ValidConfiguration(exampleState); err != nil {
		return err
	}
	return requireGameAdministrator(exampleState, "moves.AdminPlayer")
}

// ContributedPreconditions is the embedded move's contribution followed by
// AdminPlayer's own check, in the order Legal runs them.
func (a *AdminPlayer) ContributedPreconditions() []legal.Spec {
	return append(a.AnyPlayer.ContributedPreconditions(), FrameworkPrecondition(PreconditionAdminPlayer))
}

// FallbackName returns "Admin Player Move"
func (a *AdminPlayer) FallbackName(m *boardgame.GameManager) string {
	return "Admin Player Move"
}

// FallbackHelpText returns a description of the move.
func (a *AdminPlayer) FallbackHelpText() string {
	return "A move that only the game administrator can make."
}
