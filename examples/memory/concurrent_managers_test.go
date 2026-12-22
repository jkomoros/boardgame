package memory

import (
	"sync"
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/storage/memory"
)

// TestConcurrentManagers creates memory managers and games from several
// goroutines at once. Run under -race: the delegate used to memoize its name
// in an unguarded package variable, and ConfigureMoves saved the reveal and
// hide move names into package variables on every call, so parallel
// NewGameManager calls raced on both (GO-BUGS S9).
func TestConcurrentManagers(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			manager, err := boardgame.NewGameManager(NewDelegate(), memory.NewStorageManager())
			if err != nil {
				t.Errorf("NewGameManager: %v", err)
				return
			}
			if _, err := manager.NewDefaultGame(); err != nil {
				t.Errorf("NewDefaultGame: %v", err)
			}
		}()
	}
	wg.Wait()
}
