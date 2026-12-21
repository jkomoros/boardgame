package blackjack

import (
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/storage/memory"
)

// TestTurnOrderEachRound plays several rounds in which every player stands at
// once and records who is current at each stand. Every round must visit each
// player once, in seat order, starting from the same seat as the first round:
// the round order must not drift by one seat each round.
func TestTurnOrderEachRound(t *testing.T) {
	manager, err := boardgame.NewGameManager(NewDelegate(), memory.NewStorageManager())
	if err != nil {
		t.Fatalf("NewGameManager: %v", err)
	}
	const numPlayers = 4
	const rounds = 3
	game, err := manager.NewGame(numPlayers, boardgame.Variant{variantKeyMaxRounds: "10"}, nil)
	if err != nil {
		t.Fatalf("NewGame: %v", err)
	}

	stand := func() boardgame.PlayerIndex {
		t.Helper()
		current := game.CurrentState().CurrentPlayerIndex()
		if err := <-game.ProposeMove(game.MoveByName("Current Player Stand"), current); err != nil {
			t.Fatalf("player %d standing: %v", current, err)
		}
		return current
	}

	var orders [][]boardgame.PlayerIndex
	for r := 0; r < rounds; r++ {
		var order []boardgame.PlayerIndex
		for i := 0; i < numPlayers; i++ {
			order = append(order, stand())
		}
		orders = append(orders, order)
		if got := game.CurrentState().ImmutableGameState().(*gameState).RoundsCompleted; got != r+1 {
			t.Fatalf("after round %d: RoundsCompleted = %d, want %d (orders so far %v)", r, got, r+1, orders)
		}
	}

	first := orders[0][0]
	for r, order := range orders {
		for i, p := range order {
			want := boardgame.PlayerIndex((int(first) + i) % numPlayers)
			if p != want {
				t.Fatalf("round %d order %v, want every round to start at seat %d in seat order (all rounds: %v)", r, order, first, orders)
			}
		}
	}
}
