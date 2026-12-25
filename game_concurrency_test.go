package boardgame

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A reader that inflates the current state, is overtaken by a move, and only
// then gets to store what it inflated must not leave the superseded state
// behind as "current". This holds the reader inside storage, between loading
// version N and caching it, while the main loop commits past N.
func TestCurrentStateDoesNotServeStateCachedForAnOlderHead(t *testing.T) {
	game := testDefaultGame(t, false)
	storage := game.manager.Storage().(*testStorageManager)

	startVersion := game.Version()

	//Set-up left the cache warm; the reader has to miss it.
	game.cachedCurrentState.Store(nil)

	entered := make(chan struct{})
	release := make(chan struct{})
	var firstReaderHeld atomic.Bool

	storage.mu.Lock()
	storage.afterStateRead = func(gameID string, version int) {
		if gameID != game.ID() || version != startVersion {
			return
		}
		//Only the first read is held: the loop reads this version too.
		if firstReaderHeld.CompareAndSwap(false, true) {
			close(entered)
			<-release
		}
	}
	storage.mu.Unlock()

	readerResult := make(chan ImmutableState, 1)
	go func() {
		readerResult <- game.CurrentState()
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the reader never reached storage")
	}

	move := game.MoveByName("Test")
	if move == nil {
		t.Fatal("no Test move")
	}
	if err := <-game.ProposeMove(move, AdminPlayerIndex); err != nil {
		t.Fatalf("move was rejected: %v", err)
	}

	committedVersion := game.Version()
	if committedVersion <= startVersion {
		t.Fatalf("version did not advance: %d -> %d", startVersion, committedVersion)
	}

	//The loop warmed the cache for the new head on its way out. Empty it so
	//the reader's late store lands, which is the worst case: the entry it
	//leaves is the only one there.
	game.cachedCurrentState.Store(nil)
	close(release)

	stale := <-readerResult
	if stale == nil || stale.Version() != startVersion {
		t.Fatalf("held reader returned %v, want the state of version %d", stale, startVersion)
	}

	current := game.CurrentState()
	if current == nil {
		t.Fatal("no current state")
	}
	if current.Version() != committedVersion {
		t.Fatalf("CurrentState() is version %d after the head moved to %d: a reader republished a superseded state", current.Version(), committedVersion)
	}

	//And the other order: the cache already holds the new head when the late
	//reader stores. Its entry must not replace the newer one.
	if cached := game.cachedCurrentState.Load(); cached == nil || cached.version != committedVersion {
		t.Fatalf("cache entry is %+v, want one for version %d", cached, committedVersion)
	}
}

// The accessors Game documents as safe from any goroutine are called from
// several while the main loop applies moves. Run under -race this is the test
// of that contract. It deliberately looks inside private states only (State,
// never the shared one CurrentState returns), which is what the contract tells
// off-loop readers to do. Moves are gated on reader progress, so the readers
// cannot sit the whole game out.
func TestGameReadSurfaceIsSafeOffTheMainLoop(t *testing.T) {
	game := testDefaultGame(t, false)

	const readers = 4
	const moves = 25

	stop := make(chan struct{})
	failures := make(chan string, readers)
	var iterations [readers]atomic.Int64
	var versionsSeen [readers]atomic.Int64
	var wg sync.WaitGroup

	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func(reader int) {
			defer wg.Done()
			fail := func(msg string) {
				select {
				case failures <- msg:
				default:
				}
			}
			lastVersion := -1
			for {
				select {
				case <-stop:
					return
				default:
				}

				before := game.Version()
				if before < lastVersion {
					fail("Version() went backwards")
					return
				}
				if before > lastVersion {
					versionsSeen[reader].Add(1)
				}
				lastVersion = before

				//The call is safe and must name a head that was current
				//during it; what it returns is shared, so only its version,
				//which never changes, is read here.
				shared := game.CurrentState()
				after := game.Version()
				if shared == nil {
					fail("CurrentState() was nil for a published head")
					return
				}
				if shared.Version() < before || shared.Version() > after {
					fail("CurrentState() returned a version that was not the head at any point during the call")
					return
				}

				private := game.State(before)
				if private == nil || private.Version() != before {
					fail("State(v) failed for a published version")
					return
				}
				gameState, _ := concreteStates(private)
				if card := gameState.DrawDeck.ComponentAt(0); card != nil {
					if _, _, err := card.ImmutableInstance(private).ContainingImmutableStack(); err != nil {
						fail("ContainingImmutableStack on a private state: " + err.Error())
						return
					}
				}
				if _, err := game.JSONForPlayer(AdminPlayerIndex, private); err != nil {
					fail("JSONForPlayer: " + err.Error())
					return
				}
				if game.MovesForState(private) == nil {
					fail("MovesForState() was nil")
					return
				}

				_ = game.Finished()
				_ = game.Winners()
				_ = game.Modified()
				_ = game.Created()
				_ = game.Frozen()
				_ = game.AtProposalFrontier()
				_ = game.NumPlayers()
				_ = game.Agents()
				_ = game.Variant()

				record := game.StorageRecord()
				if record.Version < before {
					fail("StorageRecord() was older than a head already read")
					return
				}
				records := game.MoveRecords(0)
				if len(records) < before {
					fail("MoveRecords(0) was missing moves of a head already read")
					return
				}
				for i, record := range records {
					if record == nil || record.Version != i+1 {
						fail("MoveRecords(0) was not the moves of versions 1..n in order")
						return
					}
				}
				if _, err := game.Move(before); before > 0 && err != nil {
					fail("Move(v) failed for a published version: " + err.Error())
					return
				}

				iterations[reader].Add(1)
			}
		}(i)
	}

	//waitForReaders returns once every reader has finished a whole pass that
	//started after the call.
	waitForReaders := func() {
		var start [readers]int64
		for i := range start {
			start[i] = iterations[i].Load()
		}
		deadline := time.Now().Add(10 * time.Second)
		for i := 0; i < readers; i++ {
			for iterations[i].Load() < start[i]+2 {
				select {
				case msg := <-failures:
					close(stop)
					wg.Wait()
					t.Fatal(msg)
				default:
				}
				if time.Now().After(deadline) {
					close(stop)
					wg.Wait()
					t.Fatalf("reader %d made no progress", i)
				}
				runtime.Gosched()
			}
		}
	}

	for i := 0; i < moves; i++ {
		move := game.MoveByNameForState("Test", game.State(game.Version()))
		if move == nil {
			t.Fatal("no Test move")
		}
		//Five points ends the test game; keep it going.
		move.(*testMove).ScoreIncrement = 0
		if err := <-game.ProposeMove(move, AdminPlayerIndex); err != nil {
			t.Fatalf("move %d was rejected: %v", i, err)
		}
		waitForReaders()
	}

	close(stop)
	wg.Wait()

	select {
	case msg := <-failures:
		t.Fatal(msg)
	default:
	}

	if game.Version() < moves {
		t.Fatalf("version %d after %d moves", game.Version(), moves)
	}
	for i := 0; i < readers; i++ {
		if seen := versionsSeen[i].Load(); seen < moves {
			t.Fatalf("reader %d saw only %d distinct versions over %d moves; the test did not exercise the readers against the loop", i, seen, moves)
		}
	}
}

// The move that finishes a game is a move like any other: a resident game
// whose move cache is warm must report it.
func TestMoveRecordsIncludesTheFinishingMove(t *testing.T) {
	game := testDefaultGame(t, false)

	for i := 0; !game.Finished(); i++ {
		if i > 50 {
			t.Fatal("the test game never finished")
		}
		move := game.MoveByName("Test")
		if move == nil {
			t.Fatal("no Test move")
		}
		if err := <-game.ProposeMove(move, AdminPlayerIndex); err != nil {
			t.Fatalf("move %d was rejected: %v", i, err)
		}
		//Keep the cache warm, as a client polling the game would.
		if got := len(game.MoveRecords(0)); got != game.Version() {
			t.Fatalf("MoveRecords(0) has %d records at version %d", got, game.Version())
		}
	}
}

// ProposeMove and ModifiableGame are called from request goroutines, each
// stamping the game's last activity, while other goroutines ask whether the
// game is frozen and the cache finally freezes it.
func TestGameActivityAndFreezeAreSafeAcrossGoroutines(t *testing.T) {
	game := testDefaultGame(t, false)
	manager := game.Manager()

	const callers = 4

	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if resident := manager.ModifiableGame(game.ID()); resident != game {
					t.Error("the resident game was replaced")
					return
				}
				//Off the loop: bind the move to a private state.
				move := game.MoveByNameForState("Test", game.State(game.Version()))
				move.(*testMove).ScoreIncrement = 0
				//Rejections are fine; the proposals only have to be orderly.
				<-game.ProposeMove(move, AdminPlayerIndex)
				if game.Frozen() {
					t.Error("game froze while in use")
					return
				}
			}
		}()
	}
	wg.Wait()

	//Now freeze it under readers. Nothing is proposed here: a proposal that
	//is queued just as the loop exits is never answered, which is a separate
	//problem from the one this test is about.
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !game.Frozen() {
				runtime.Gosched()
			}
		}()
	}
	manager.freezeGame(game)
	wg.Wait()

	if err := <-game.ProposeMove(game.MoveByName("Test"), AdminPlayerIndex); err == nil {
		t.Fatal("a frozen game accepted a proposal")
	}
}
