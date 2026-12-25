package moves

import (
	"sync"
	"testing"

	"github.com/jkomoros/boardgame"
)

// TestNoProgressionCacheIsPerManager pins that the "moves with no
// progression" set belongs to a manager, not to a game name (GO-BUGS S8). Every
// fixture in this package must be named "moves", so two managers with
// different moves under one name used to share whichever answer was computed
// first.
func TestNoProgressionCacheIsPerManager(t *testing.T) {
	unordered := func(manager *boardgame.GameManager) []boardgame.MoveConfig {
		auto := NewAutoConfigurer(manager.Delegate())
		return Add(auto.MustConfig(new(FinishTurn)))
	}
	ordered := func(manager *boardgame.GameManager) []boardgame.MoveConfig {
		auto := NewAutoConfigurer(manager.Delegate())
		return AddOrderedForPhase(phaseDrawAgain, auto.MustConfig(new(FinishTurn)), auto.MustConfig(new(NoOp)))
	}

	unorderedManager, err := newGameManager(unordered)
	if err != nil {
		t.Fatalf("unordered manager: %v", err)
	}
	orderedManager, err := newGameManager(ordered)
	if err != nil {
		t.Fatalf("ordered manager: %v", err)
	}

	if !noProgressionMoveTypes(unorderedManager)["Finish Turn"] {
		t.Error("a move with no progression was not listed as such")
	}
	if noProgressionMoveTypes(orderedManager)["Finish Turn"] {
		t.Error("a move in an ordered progression was listed as having none, because another manager of the same name was asked first")
	}

	//Concurrent managers must be able to share the cache.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			manager, err := newGameManager(ordered)
			if err != nil {
				t.Errorf("manager: %v", err)
				return
			}
			if noProgressionMoveTypes(manager)["Finish Turn"] {
				t.Error("concurrent manager got the wrong answer")
			}
		}()
	}
	wg.Wait()
}
