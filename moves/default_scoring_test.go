package moves

import (
	"reflect"
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/storage/memory"
)

// scoringDelegate scores each player by a fixed table once ended is set, so
// base.GameDelegate's default CheckGameFinished can be asked about any score
// distribution.
type scoringDelegate struct {
	gameDelegate
	ended        bool
	scores       []int
	lowScoreWins bool
}

func (s *scoringDelegate) GameEndConditionMet(state boardgame.ImmutableState) bool {
	return s.ended
}

func (s *scoringDelegate) LowScoreWins() bool {
	return s.lowScoreWins
}

func (s *scoringDelegate) PlayerScore(pState boardgame.ImmutableSubState) int {
	return s.scores[pState.StatePropertyRef().PlayerIndex]
}

// TestDefaultCheckGameFinishedNegativeScores pins that the default scoring
// picks a winner when every score is negative (GO-BUGS S4): the maximum used
// to start at 0, so nobody matched it and the game ended with no winners.
func TestDefaultCheckGameFinishedNegativeScores(t *testing.T) {
	tests := []struct {
		name         string
		scores       []int
		lowScoreWins bool
		want         []boardgame.PlayerIndex
	}{
		{"all negative", []int{-5, -2, -9, -2}, false, []boardgame.PlayerIndex{1, 3}},
		{"mixed", []int{-5, 3, 0, 3}, false, []boardgame.PlayerIndex{1, 3}},
		{"all zero", []int{0, 0, 0, 0}, false, []boardgame.PlayerIndex{0, 1, 2, 3}},
		{"low wins, all negative", []int{-5, -2, -9, -2}, true, []boardgame.PlayerIndex{2}},
		{"low wins, positive", []int{5, 2, 9, 2}, true, []boardgame.PlayerIndex{1, 3}},
	}
	for _, test := range tests {
		delegate := &scoringDelegate{gameDelegate: gameDelegate{moveInstaller: defaultMoveInstaller}}
		manager, err := boardgame.NewGameManager(delegate, memory.NewStorageManager())
		if err != nil {
			t.Fatalf("%s: NewGameManager: %v", test.name, err)
		}
		game, err := manager.NewDefaultGame()
		if err != nil {
			t.Fatalf("%s: NewDefaultGame: %v", test.name, err)
		}
		delegate.ended = true
		delegate.scores = test.scores
		delegate.lowScoreWins = test.lowScoreWins
		finished, winners := delegate.CheckGameFinished(game.CurrentState())
		if !finished {
			t.Errorf("%s: not finished", test.name)
		}
		if !reflect.DeepEqual(winners, test.want) {
			t.Errorf("%s: winners = %v, want %v", test.name, winners, test.want)
		}
	}
}
