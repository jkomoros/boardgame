package checkers

import (
	"testing"

	"github.com/jkomoros/boardgame"
)

// TestPlaceTokenLegalCustomNoTokensLeft pins that Place Token's LegalCustom
// refuses, rather than panics, once every token is placed. The full legality
// ledger runs LegalCustom even after the declarative StackNotEmpty
// precondition has failed.
func TestPlaceTokenLegalCustomNoTokensLeft(t *testing.T) {
	game, base := newMoveMoveTokenGame(t)
	g := base.ImmutableGameState().(*gameState)
	if n := g.UnusedTokens.NumComponents(); n != 0 {
		t.Fatalf("after set-up %d tokens are unplaced, want 0", n)
	}
	move := game.MoveByName("Place Token").(*movePlaceToken)
	move.DefaultsForState(base)

	var legalErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("LegalCustom panicked with no tokens left: %v", r)
			}
		}()
		legalErr = move.LegalCustom(base, boardgame.AdminPlayerIndex)
	}()
	if legalErr == nil {
		t.Error("LegalCustom accepted placing a token with none left")
	}
}
