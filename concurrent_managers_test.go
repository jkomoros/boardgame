package boardgame

import (
	"sync"
	"testing"
)

// TestConcurrentManagersAndGames creates managers that share one enum set, and
// games on them, from several goroutines at once. Run under -race: finishing a
// shared enum.Set and drawing game ids from one shared *rand.Rand both used to
// race.
func TestConcurrentManagersAndGames(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			manager, err := NewGameManager(defaultTestGameDelegate(0), newTestStorageManager())
			if err != nil {
				t.Errorf("NewGameManager: %v", err)
				return
			}
			for j := 0; j < 4; j++ {
				if _, err := manager.NewDefaultGame(); err != nil {
					t.Errorf("NewDefaultGame: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
