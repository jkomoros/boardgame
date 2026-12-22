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

// TestDeckGenericComponentConcurrent asks a fresh deck for its generic
// component from several goroutines at once. Run under -race: it was built
// lazily with no guard (issue #168), and concurrent games sanitize against
// one manager's decks.
func TestDeckGenericComponentConcurrent(t *testing.T) {
	deck := NewDeck()
	results := make([]Component, 8)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = deck.GenericComponent()
		}()
	}
	wg.Wait()
	for i, result := range results {
		if result != results[0] {
			t.Errorf("goroutine %d got a different generic component", i)
		}
	}
}
