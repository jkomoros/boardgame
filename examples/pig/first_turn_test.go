package pig

import (
	"testing"

	"github.com/jkomoros/boardgame"
	storagememory "github.com/jkomoros/boardgame/storage/memory"
)

// TestStartingPlayerGetsFirstTurn pins that the randomly chosen starting
// player is not bust before taking a turn: set-up must leave the die counted,
// so Count Die does not fire on the die's initial face (a 1, a bust) and
// Finish Turn does not pass play on. Over many games the starting player
// must vary and no move may have been applied after set-up.
func TestStartingPlayerGetsFirstTurn(t *testing.T) {
	manager, err := boardgame.NewGameManager(NewDelegate(), storagememory.NewStorageManager())
	if err != nil {
		t.Fatalf("building manager: %v", err)
	}

	starters := map[boardgame.PlayerIndex]bool{}

	for i := 0; i < 20; i++ {
		game, err := manager.NewDefaultGame()
		if err != nil {
			t.Fatalf("building default game: %v", err)
		}
		state := game.CurrentState()
		for _, rec := range game.MoveRecords(game.Version()) {
			if rec.Name == "Count Die" || rec.Name == "Finish Turn" {
				t.Fatalf("game %d: %q applied during set-up (moves: %d), so the starting player lost their turn", i, rec.Name, len(game.MoveRecords(game.Version())))
			}
		}
		current := state.CurrentPlayerIndex()
		_, players := concreteStates(state)
		p := players[current]
		if p.Eliminated || p.Done || p.RoundScore != 0 || !p.DieCounted {
			t.Fatalf("game %d: current player %d starts as %+v, want a fresh turn", i, current, *p)
		}
		if err := <-game.ProposeMove(game.MoveByName("Roll Dice"), current); err != nil {
			t.Fatalf("game %d: starting player %d cannot roll: %v", i, current, err)
		}
		starters[current] = true
	}

	if len(starters) < 2 {
		t.Errorf("starting players %v: want the random choice to vary", starters)
	}
}
