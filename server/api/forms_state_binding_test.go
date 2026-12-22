package api

import (
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/examples/tictactoe"
)

// TestGenerateFormsWithLegalityBindsMovesToTheEvaluatedState covers forms for
// a state older than the head (first-load /info returns state 0 when only
// fix-up moves have run). Legality used to be evaluated on that state with
// moves whose defaults were bound to the head, so a move legal at the older
// state could be reported illegal (or the reverse), and its field defaults
// came from the head.
func TestGenerateFormsWithLegalityBindsMovesToTheEvaluatedState(t *testing.T) {
	storage := newLegalLedgerStorage()
	manager, err := boardgame.NewGameManager(tictactoe.NewDelegate(), storage)
	if err != nil {
		t.Fatal(err)
	}
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatal(err)
	}
	before := game.CurrentState()

	move := game.MoveByName("Place Token")
	if err := move.ReadSetter().SetIntProp("Slot", 3); err != nil {
		t.Fatal(err)
	}
	if err := <-game.ProposeMove(move, 0); err != nil {
		t.Fatal(err)
	}
	if game.CurrentState().Version() == before.Version() {
		t.Fatal("proposing a move did not advance the game")
	}

	server := &Server{}
	forms := server.generateFormsWithLegality(game, before, 0)
	form := findMoveForm(forms, "Place Token")
	if form == nil {
		t.Fatal("player 0 got no Place Token form at the state where it was their turn")
	}
	if !form.LegalForPlayer {
		t.Errorf("Place Token at version %d not legal for player 0: %s", before.Version(), form.LegalForPlayerError)
	}
	want := game.MoveByNameForState("Place Token", before)
	for _, field := range form.Fields {
		wantValue, err := want.ReadSetter().Prop(field.Name)
		if err != nil {
			t.Fatal(err)
		}
		if field.DefaultValue != wantValue {
			t.Errorf("field %s default = %v; want %v (bound to version %d)", field.Name, field.DefaultValue, wantValue, before.Version())
		}
	}
}
