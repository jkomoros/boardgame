package blackjack

import (
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/storage/memory"
)

// TestRevealHiddenCardLegalCustomEmptyHand pins that Reveal Hidden Card's
// LegalCustom refuses, rather than panics, for a player with no hidden card.
// The full legality ledger runs LegalCustom even after the declarative
// "reveal.no_hidden_card" precondition has failed.
func TestRevealHiddenCardLegalCustomEmptyHand(t *testing.T) {
	manager, err := boardgame.NewGameManager(NewDelegate(), memory.NewStorageManager())
	if err != nil {
		t.Fatalf("NewGameManager: %v", err)
	}
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatalf("NewDefaultGame: %v", err)
	}
	copied, err := game.CurrentState().Copy(false)
	if err != nil {
		t.Fatalf("copying state: %v", err)
	}
	state := copied.(boardgame.State)
	_, players := concreteStates(state)
	for players[0].HiddenHand.NumComponents() > 0 {
		if err := players[0].HiddenHand.First().MoveToFirstSlot(players[0].VisibleHand); err != nil {
			t.Fatalf("emptying hidden hand: %v", err)
		}
	}

	move := game.MoveByName("Reveal Hidden Card").(*moveRevealHiddenCard)
	move.TargetPlayerIndex = 0

	var legalErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("LegalCustom panicked on an empty hidden hand: %v", r)
			}
		}()
		legalErr = move.LegalCustom(state, boardgame.AdminPlayerIndex)
	}()
	if legalErr == nil {
		t.Error("LegalCustom accepted revealing from an empty hidden hand")
	}
}
