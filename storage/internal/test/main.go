/*
Package test is a package that is used to run a boardgame/server.StorageManager
implementation through its paces and verify it does everything correctly.
*/
package test

import (
	"encoding/json"
	"log"
	"reflect"
	"sort"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jkomoros/boardgame/enum"
	"github.com/jkomoros/boardgame/server/api"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/examples/blackjack"
	"github.com/jkomoros/boardgame/examples/memory"
	"github.com/jkomoros/boardgame/examples/tictactoe"
	"github.com/jkomoros/boardgame/server/api/extendedgame"
	"github.com/jkomoros/boardgame/server/api/listing"
	"github.com/jkomoros/boardgame/server/api/seatpresentation"
	"github.com/jkomoros/boardgame/server/api/tablelease"
	"github.com/jkomoros/boardgame/server/api/users"
	"github.com/workfit/tester/assert"
)

// StorageManager is the interface for everything that needs to be connected.
// It's just api.StorageManager with one more method.
type StorageManager interface {
	api.StorageManager

	//CleanUp will be called when a given manager is done and can be dispoed of.
	CleanUp()
}

type managerMap map[string]*boardgame.GameManager

func (m managerMap) Get(name string) *boardgame.GameManager {
	return m[name]
}

// StorageManagerFactory vends a new StorageManager to test. Users of this
// package provide one.
type StorageManagerFactory func() StorageManager

// Test is the primary entrypoint for this package, running BasicTest, UsersTest,
// AgentsTest, and ListingTest.
func Test(factory StorageManagerFactory, testName string, connectConfig string, t *testing.T) {

	BasicTest(factory, testName, connectConfig, t)
	UsersTest(factory, testName, connectConfig, t)
	AgentsTest(factory, testName, connectConfig, t)
	ListingTest(factory, testName, connectConfig, t)
	TableLeaseTest(factory, connectConfig, t)
	ProposalFrontierTest(factory, connectConfig, t)
	AtomicGameStateMoveTest(factory, connectConfig, t)
	TimerWakeupStorageTest(factory, connectConfig, t)
	StoredRevisionRoundTripTest(factory, connectConfig, t)

}

// StoredRevisionRoundTripTest verifies that a backend returns the stored
// revision of a move record and of a state envelope exactly as they were
// saved, and that a record saved without one comes back without one. See
// boardgame.StoredRevisionDelegate.
func StoredRevisionRoundTripTest(factory StorageManagerFactory, connectConfig string, t *testing.T) {
	storage := factory()
	defer storage.Close()
	defer storage.CleanUp()
	if err := storage.Connect(connectConfig); err != nil {
		t.Fatal("Unexpected error connecting: ", err)
	}
	manager, err := boardgame.NewGameManager(tictactoe.NewDelegate(), storage)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Internals().Close()
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatal(err)
	}

	stateRevision := func(record boardgame.StateStorageRecord) int {
		t.Helper()
		var envelope struct{ Revision int }
		if err := json.Unmarshal(record, &envelope); err != nil {
			t.Fatal(err)
		}
		return envelope.Revision
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(game.CurrentState().StorageRecord(), &envelope); err != nil {
		t.Fatal(err)
	}

	// Save two further versions directly: one stamped with a revision, then
	// one with none, so both orders of the filesystem diff are exercised.
	head := game.StorageRecord()
	firstVersion := head.Version
	for _, revision := range []int{3, 0} {
		head.Version++
		if revision == 0 {
			delete(envelope, "Revision")
		} else {
			envelope["Revision"] = json.RawMessage(strconv.Itoa(revision))
		}
		state, err := json.Marshal(envelope)
		if err != nil {
			t.Fatal(err)
		}
		move := &boardgame.MoveStorageRecord{
			Name:      "Stored Revision Test",
			Version:   head.Version,
			Initiator: head.Version,
			Timestamp: head.Created.Add(time.Duration(head.Version) * time.Second),
			Blob:      json.RawMessage(`{}`),
			Revision:  revision,
		}
		if err := storage.SaveGameAndCurrentState(head, state, move); err != nil {
			t.Fatal("couldn't save a record with stored revision ", revision, ": ", err)
		}
	}

	for i, want := range []int{3, 0} {
		version := firstVersion + 1 + i
		move, err := storage.Move(game.ID(), version)
		if err != nil {
			t.Fatal(err)
		}
		if move.Revision != want {
			t.Errorf("move %d came back with stored revision %d; want %d", version, move.Revision, want)
		}
		state, err := storage.State(game.ID(), version)
		if err != nil {
			t.Fatal(err)
		}
		if got := stateRevision(state); got != want {
			t.Errorf("state %d came back with stored revision %d; want %d", version, got, want)
		}
	}

	moves, err := storage.Moves(game.ID(), firstVersion, firstVersion+2)
	if err != nil {
		t.Fatal(err)
	}
	if len(moves) != 2 || moves[0].Revision != 3 || moves[1].Revision != 0 {
		t.Errorf("Moves did not round-trip stored revisions 3 then 0: %+v", moves)
	}
	state, err := storage.State(game.ID(), firstVersion)
	if err != nil {
		t.Fatal(err)
	}
	if got := stateRevision(state); got != 0 {
		t.Errorf("a state saved by the engine came back with stored revision %d", got)
	}
}

// TimerWakeupStorageTest verifies every first-party backend exposes its
// storage-level discovery path and can scan an empty game-name partition.
func TimerWakeupStorageTest(factory StorageManagerFactory, connectConfig string, t *testing.T) {
	storage := factory()
	defer storage.Close()
	defer storage.CleanUp()
	if err := storage.Connect(connectConfig); err != nil {
		t.Fatal("Unexpected error connecting: ", err)
	}
	if !boardgame.SupportsTimerWakeupStorage(storage) {
		t.Fatal("first-party storage does not support durable timer discovery")
	}
	wakeups, err := storage.(boardgame.TimerWakeupStorage).TimerWakeups("missing-game-type")
	if err != nil {
		t.Fatal(err)
	}
	if len(wakeups) != 0 {
		t.Fatalf("empty timer partition returned %d wakeups", len(wakeups))
	}
}

// AtomicGameStateMoveTest verifies that a later record failure rolls back an
// earlier game-head update in the same save operation.
func AtomicGameStateMoveTest(factory StorageManagerFactory, connectConfig string, t *testing.T) {
	storage := factory()
	defer storage.Close()
	defer storage.CleanUp()
	if err := storage.Connect(connectConfig); err != nil {
		t.Fatal("Unexpected error connecting: ", err)
	}
	manager, err := boardgame.NewGameManager(tictactoe.NewDelegate(), storage)
	if err != nil {
		t.Fatal(err)
	}
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatal(err)
	}

	failedHead := game.StorageRecord()
	failedHead.Finished = true
	if err := storage.SaveGameAndCurrentState(failedHead, game.CurrentState().StorageRecord(), nil); err == nil {
		t.Fatal("duplicate state save unexpectedly succeeded")
	}
	stored, err := storage.Game(game.ID())
	if err != nil {
		t.Fatal(err)
	}
	if stored.Finished {
		t.Fatal("failed save partially updated the durable game head")
	}
	stored.Finished = true
	reloaded, err := storage.Game(game.ID())
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Finished {
		t.Fatal("mutating a returned game record changed the durable game head without a save")
	}
}

// SequentialGameVersionTest verifies that a backend rejects a durable head
// which skips over the version it currently stores.
func SequentialGameVersionTest(factory StorageManagerFactory, connectConfig string, t *testing.T) {
	storage := factory()
	defer storage.Close()
	defer storage.CleanUp()
	if err := storage.Connect(connectConfig); err != nil {
		t.Fatal("Unexpected error connecting: ", err)
	}
	manager, err := boardgame.NewGameManager(tictactoe.NewDelegate(), storage)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Internals().Close()
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatal(err)
	}

	skipped := game.StorageRecord()
	skipped.Version += 2
	if err := storage.SaveGameAndCurrentState(skipped, game.CurrentState().StorageRecord(), nil); err == nil {
		t.Fatal("save which skipped a game version unexpectedly succeeded")
	}
	stored, err := storage.Game(game.ID())
	if err != nil {
		t.Fatal(err)
	}
	if stored.Version != game.Version() {
		t.Fatalf("skipped save changed durable head to %d; want %d", stored.Version, game.Version())
	}
}

// ProposalFrontierTest verifies the durable marker contract shared by every
// first-party backend, including rejection of a stale head version.
func ProposalFrontierTest(factory StorageManagerFactory, connectConfig string, t *testing.T) {
	storage := factory()
	defer storage.Close()
	defer storage.CleanUp()
	if err := storage.Connect(connectConfig); err != nil {
		t.Fatal("Unexpected error connecting: ", err)
	}
	frontiers, ok := any(storage).(boardgame.ProposalFrontierStorage)
	if !ok {
		t.Fatal("first-party storage does not persist proposal frontiers")
	}
	manager, err := boardgame.NewGameManager(tictactoe.NewDelegate(), storage)
	if err != nil {
		t.Fatal(err)
	}
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatal(err)
	}
	version := game.Version()
	if err := frontiers.SaveProposalFrontier(game.ID(), version, version); err != nil {
		t.Fatal(err)
	}
	stored, err := storage.Game(game.ID())
	if err != nil || stored == nil || !stored.ProposalFrontierKnown || stored.ProposalFrontierVersion != version {
		t.Fatalf("stored frontier = %#v, err = %v", stored, err)
	}
	if err := frontiers.SaveProposalFrontier(game.ID(), version+1, version+1); err == nil {
		t.Fatal("stale proposal-frontier write succeeded")
	}
	if err := frontiers.SaveProposalFrontier(game.ID(), version, -1); err != nil {
		t.Fatal(err)
	}
	stored, err = storage.Game(game.ID())
	if err != nil || stored == nil || stored.ProposalFrontierKnown {
		t.Fatalf("invalidated frontier = %#v, err = %v", stored, err)
	}
}

// TableLeaseTest verifies that a storage manager provides a true atomic CAS
// boundary for companion Table ownership. In particular, this catches
// read-then-write implementations that work in single-request tests but admit
// multiple winners under contention.
func TableLeaseTest(factory StorageManagerFactory, connectConfig string, t *testing.T) {
	storage := factory()
	defer storage.Close()
	defer storage.CleanUp()
	if err := storage.Connect(connectConfig); err != nil {
		t.Fatal("Unexpected error connecting: ", err.Error())
	}

	const gameID = "lease-cas-test"
	lease, err := storage.CompanionTableLease(gameID)
	if err != nil || lease != nil {
		t.Fatalf("new lease should be absent; got lease=%+v err=%v", lease, err)
	}
	if _, _, err := storage.CompareAndSwapCompanionTableLease(gameID, 0, nil); err == nil {
		t.Fatal("nil lease replacement should be rejected")
	}
	if _, _, err := storage.CompareAndSwapCompanionTableLease(gameID, 0, &tablelease.StorageRecord{GameID: "other"}); err == nil {
		t.Fatal("mismatched lease game ID should be rejected")
	}
	if _, _, err := storage.CompareAndSwapCompanionTableLease(gameID, 0, &tablelease.StorageRecord{TransferID: "partial"}); err == nil {
		t.Fatal("partial Table transfer should be rejected")
	}

	const contenders = 24
	type result struct {
		lease   *tablelease.StorageRecord
		swapped bool
		err     error
	}
	results := make(chan result, contenders)
	var wg sync.WaitGroup
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func(contender int) {
			defer wg.Done()
			current, swapped, err := storage.CompareAndSwapCompanionTableLease(gameID, 0, &tablelease.StorageRecord{
				DeviceID:     "device-" + strconv.Itoa(contender),
				SecretDigest: "digest-" + strconv.Itoa(contender),
				HolderUserID: "user-" + strconv.Itoa(contender),
				Expires:      int64(1000 + contender),
			})
			results <- result{current, swapped, err}
		}(i)
	}
	wg.Wait()
	close(results)

	winners := 0
	for result := range results {
		if result.err != nil {
			t.Fatalf("contending CAS returned error: %v", result.err)
		}
		if result.lease == nil || result.lease.Generation != 1 {
			t.Fatalf("contending CAS returned invalid current lease: %+v", result.lease)
		}
		if result.swapped {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("initial CAS had %d winners; want exactly 1", winners)
	}

	stored, err := storage.CompanionTableLease(gameID)
	if err != nil || stored == nil || stored.Generation != 1 || stored.GameID != gameID {
		t.Fatalf("invalid stored winning lease: %+v err=%v", stored, err)
	}
	winnerDevice := stored.DeviceID
	stored.DeviceID = "mutated-by-caller"
	storedAgain, err := storage.CompanionTableLease(gameID)
	if err != nil || storedAgain.DeviceID != winnerDevice {
		t.Fatalf("lease read was not a defensive copy: %+v err=%v", storedAgain, err)
	}

	const transferID = "0123456789abcdef0123456789abcdef"
	const transferTokenDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	const transferCodeDigest = "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	renewed, swapped, err := storage.CompareAndSwapCompanionTableLease(gameID, 1, &tablelease.StorageRecord{
		DeviceID: winnerDevice, SecretDigest: "renewed", HolderUserID: "holder", Expires: 5000,
		TransferID: transferID, TransferTokenDigest: transferTokenDigest,
		TransferCodeDigest: transferCodeDigest, TransferExpires: 4000,
	})
	if err != nil || !swapped || renewed.Generation != 2 || renewed.SecretDigest != "renewed" {
		t.Fatalf("valid renewal failed: %+v swapped=%v err=%v", renewed, swapped, err)
	}
	storedTransfer, err := storage.CompanionTableLease(gameID)
	if err != nil || storedTransfer.TransferID != transferID ||
		storedTransfer.TransferTokenDigest != transferTokenDigest ||
		storedTransfer.TransferCodeDigest != transferCodeDigest || storedTransfer.TransferExpires != 4000 {
		t.Fatalf("pending transfer fields were not preserved: %+v err=%v", storedTransfer, err)
	}

	const targetDeviceID = "fedcba9876543210fedcba9876543210"
	redeemed, swapped, err := storage.CompareAndSwapCompanionTableLease(gameID, 2, &tablelease.StorageRecord{
		DeviceID: targetDeviceID, SecretDigest: "target", HolderUserID: "holder", Expires: 6000,
		TransferID: transferID, TransferTokenDigest: transferTokenDigest,
		TransferCodeDigest: transferCodeDigest, TransferExpires: 4000,
		TransferTargetDeviceID: targetDeviceID, PreviousDeviceID: "0123456789abcdef0123456789abcdef",
		TransitionKind: tablelease.TransitionTransfer,
	})
	if err != nil || !swapped || redeemed.Generation != 3 || redeemed.TransferTargetDeviceID != targetDeviceID ||
		redeemed.TransitionKind != tablelease.TransitionTransfer {
		t.Fatalf("redeemed transfer receipt failed: %+v swapped=%v err=%v", redeemed, swapped, err)
	}
	stale, swapped, err := storage.CompareAndSwapCompanionTableLease(gameID, 1, &tablelease.StorageRecord{DeviceID: "stale"})
	if err != nil || swapped || stale == nil || stale.Generation != 3 || stale.DeviceID != targetDeviceID {
		t.Fatalf("stale CAS did not return current record: %+v swapped=%v err=%v", stale, swapped, err)
	}

	released, swapped, err := storage.CompareAndSwapCompanionTableLease(gameID, 3, &tablelease.StorageRecord{})
	if err != nil || !swapped || released.Generation != 4 || released.DeviceID != "" || released.SecretDigest != "" ||
		released.TransferID != "" || released.TransferTargetDeviceID != "" || released.TransitionKind != "" {
		t.Fatalf("release tombstone failed: %+v swapped=%v err=%v", released, swapped, err)
	}
}

// BasicTest does the basic tests
func BasicTest(factory StorageManagerFactory, testName string, connectConfig string, t *testing.T) {
	storage := factory()

	defer storage.Close()

	defer storage.CleanUp()

	if err := storage.Connect(connectConfig); err != nil {
		t.Fatal("Unexpected error connecting: ", err.Error())
	}

	assert.For(t).ThatActual(storage.Name()).Equals(testName)

	managers := make(managerMap)

	tictactoeManager, _ := boardgame.NewGameManager(tictactoe.NewDelegate(), storage)

	managers[tictactoeManager.Delegate().Name()] = tictactoeManager

	memoryManager, _ := boardgame.NewGameManager(memory.NewDelegate(), storage)

	managers[memoryManager.Delegate().Name()] = memoryManager

	tictactoeGame, err := tictactoeManager.NewDefaultGame()

	assert.For(t).ThatActual(err).IsNil()

	eGame, err := storage.ExtendedGame(tictactoeGame.ID())

	if err != nil {
		t.Error("Error getting eGame: " + err.Error())
	}

	assert.For(t).ThatActual(eGame).IsNotNil()

	assert.For(t).ThatActual(tictactoeGame.Created().UnixNano()-tictactoeGame.Modified().UnixNano() < 100).IsTrue()

	assert.For(t).ThatActual(eGame.Owner).Equals("")

	eGame.Owner = "Foo"

	// Set a room code so we can exercise GameByRoomCode later.
	eGame.CompanionRoomCode = "ABCD"

	lastSeenTimestamp := tictactoeGame.Modified()

	err = storage.UpdateExtendedGame(tictactoeGame.ID(), eGame)

	assert.For(t).ThatActual(err).IsNil()

	newEGame, err := storage.ExtendedGame(tictactoeGame.ID())

	assert.For(t).ThatActual(err).IsNil()

	assert.For(t).ThatActual(newEGame).Equals(eGame)

	// GameByRoomCode round-trips: the just-set code resolves to the gameID.
	gotID, err := storage.GameByRoomCode("ABCD")
	assert.For(t).ThatActual(err).IsNil()
	assert.For(t).ThatActual(gotID).Equals(tictactoeGame.ID())

	// Unknown code returns "" with no error.
	gotID, err = storage.GameByRoomCode("QQQQ")
	assert.For(t).ThatActual(err).IsNil()
	assert.For(t).ThatActual(gotID).Equals("")

	// Empty code is treated as a non-match (don't accidentally return a game
	// with an empty CompanionRoomCode just because the input was empty).
	gotID, err = storage.GameByRoomCode("")
	assert.For(t).ThatActual(err).IsNil()
	assert.For(t).ThatActual(gotID).Equals("")

	// SeatPresentation round-trip: absent → set → get → clear → absent.
	gotSeat, err := storage.SeatPresentation(tictactoeGame.ID(), 0)
	assert.For(t).ThatActual(err).IsNil()
	if gotSeat != nil {
		t.Errorf("Expected no seat presentation initially, got %+v", gotSeat)
	}

	seatRec := &seatpresentation.StorageRecord{
		GameID:      tictactoeGame.ID(),
		PlayerIndex: 0,
		DisplayName: "BrightFox",
		AvatarSlug:  "fox-star-tl-bloom",
	}
	err = storage.SetSeatPresentation(seatRec)
	assert.For(t).ThatActual(err).IsNil()

	gotSeat, err = storage.SeatPresentation(tictactoeGame.ID(), 0)
	assert.For(t).ThatActual(err).IsNil()
	if gotSeat == nil {
		t.Fatal("Expected seat presentation after Set, got nil")
	}
	assert.For(t).ThatActual(gotSeat.DisplayName).Equals("BrightFox")
	assert.For(t).ThatActual(gotSeat.AvatarSlug).Equals("fox-star-tl-bloom")

	// Update (same seat) replaces, doesn't append.
	seatRec.DisplayName = "ShyOtter"
	err = storage.SetSeatPresentation(seatRec)
	assert.For(t).ThatActual(err).IsNil()
	gotSeat, err = storage.SeatPresentation(tictactoeGame.ID(), 0)
	assert.For(t).ThatActual(err).IsNil()
	if gotSeat == nil {
		t.Fatal("Expected seat presentation after second Set, got nil")
	}
	assert.For(t).ThatActual(gotSeat.DisplayName).Equals("ShyOtter")

	// Clear removes the row.
	err = storage.ClearSeatPresentation(tictactoeGame.ID(), 0)
	assert.For(t).ThatActual(err).IsNil()
	gotSeat, err = storage.SeatPresentation(tictactoeGame.ID(), 0)
	assert.For(t).ThatActual(err).IsNil()
	if gotSeat != nil {
		t.Errorf("Expected nil seat presentation after Clear, got %+v", gotSeat)
	}

	move := tictactoeGame.MoveByName("Place Token")

	if move == nil {
		t.Fatal(testName, "Couldn't find a move")
	}

	if err := <-tictactoeGame.ProposeMove(move, boardgame.AdminPlayerIndex); err != nil {
		t.Fatal(testName, "Couldn't make move", err)
	}

	eGame, err = storage.ExtendedGame(tictactoeGame.ID())

	assert.For(t).ThatActual(err).IsNil()

	assert.For(t).ThatActual(tictactoeGame.Modified().After(lastSeenTimestamp)).IsTrue()

	refriedMove, err := tictactoeGame.Move(1)

	assert.For(t).ThatActual(err).IsNil()
	assert.For(t).ThatActual(refriedMove.Info().Version()).Equals(1)

	if got := refriedMove.Info().ConcreteMove(); got != refriedMove {
		t.Fatal(testName, "Refried move's ConcreteMove was not itself")
	}
	if got := move.Info().ConcreteMove(); got != move {
		t.Fatal(testName, "Original move's ConcreteMove was not itself")
	}
	if refriedMove.Info().ConcreteMove() == move {
		t.Fatal(testName, "Refried move retained the original move's runtime identity")
	}

	// MoveInfo is engine-owned runtime affiliation rather than persisted move
	// data, so remove it before comparing the concrete persisted properties.

	move.SetInfo(nil)
	refriedMove.SetInfo(nil)

	assert.For(t).ThatActual(refriedMove).Equals(move)

	refriedMoves, err := storage.Moves(tictactoeGame.ID(), 0, 2)

	assert.For(t).ThatActual(err).IsNil()

	//The 0'th move doesn't exist
	assert.For(t).ThatActual(len(refriedMoves)).Equals(2)

	//Make sure they're ascending
	lastVersion := 0
	for i, move := range refriedMoves {
		assert.For(t, i).ThatActual(move.Version > lastVersion).IsTrue()
		lastVersion = move.Version
		if i > 0 {
			assert.For(t).ThatActual(move.Phase).Equals(enum.EnumKey(1))
		}
	}

	//OK, now test that the manager and SetUp and everyone did the right thing.

	localGame, err := storage.Game(tictactoeGame.ID())

	if err != nil {
		t.Error(testName, "Unexpected error", err)
	}

	if localGame == nil {
		t.Fatal(testName, "Couldn't get game copy out")
	}

	assert.For(t).ThatActual(tictactoeGame.StorageRecord().SecretSalt).Equals(localGame.SecretSalt)

	blob, err := json.MarshalIndent(tictactoeGame.StorageRecord(), "", "  ")

	if err != nil {
		t.Fatal(testName, "couldn't marshal game", err)
	}

	localBlob, err := json.MarshalIndent(localGame, "", "  ")

	if err != nil {
		t.Fatal(testName, "Couldn't marshal localGame", err)
	}

	compareJSONObjects(blob, localBlob, testName+"Comparing game and local game", t)

	//Verify that if the game is stored with wrong name that doesn't match manager it won't load up.

	variant := boardgame.Variant{
		"numcards": "small",
		"cardset":  "all",
	}

	memoryGame, err := memoryManager.NewGame(0, variant, nil)

	assert.For(t).ThatActual(variant).Equals(memoryGame.Variant())

	refriedMemoryGame := memoryManager.Game(memoryGame.ID())

	assert.For(t).ThatActual(refriedMemoryGame).IsNotNil()

	assert.For(t).ThatActual(refriedMemoryGame.Variant()).Equals(memoryGame.Variant())

	games := storage.ListGames(10, listing.All, "", "")

	if games == nil {
		t.Error(testName, "ListGames gave back nothing")
	}

	if len(games) != 2 {
		t.Error(testName, "We called listgames with a tictactoe game and a blackjack game, but got", len(games), "back.")
	}

	lastSeenTimestamp = time.Date(3000, 1, 1, 1, 1, 1, 1, time.UTC)

	for _, game := range games {
		if game.Modified.After(lastSeenTimestamp) {
			t.Error("Games were not sorted descending by lastSeenTimeStamp")
		}
		lastSeenTimestamp = game.Modified
	}

	//TODO: figure out how to test that name is matched when retrieving from store.

}

// UsersTest does the basic tests of Users
func UsersTest(factory StorageManagerFactory, testName string, connectConfig string, t *testing.T) {
	storage := factory()

	defer storage.Close()

	defer storage.CleanUp()

	if err := storage.Connect(connectConfig); err != nil {
		t.Fatal("Err connecting to storage: ", err)
	}

	manager, _ := boardgame.NewGameManager(tictactoe.NewDelegate(), storage)

	game, _ := manager.NewGame(2, nil, nil)

	var nilIds []string

	ids := storage.UserIDsForGame("DEADBEEF")

	assert.For(t).ThatActual(ids).Equals(nilIds)

	ids = storage.UserIDsForGame(game.ID())

	assert.For(t).ThatActual(ids).Equals([]string{"", ""})

	userID := "THISISAVERYLONGUSERIDTOTESTTHATWEDONTCLIPSHORTUSERIDSTOOAGGRESSIVELY"

	cookie := "MYCOOKIE"

	fetchedUser := storage.GetUserByID(userID)

	var nilUser *users.StorageRecord

	assert.For(t).ThatActual(fetchedUser).Equals(nilUser)

	user := &users.StorageRecord{ID: userID}

	err := storage.UpdateUser(user)

	assert.For(t).ThatActual(err).IsNil()

	fetchedUser = storage.GetUserByID(userID)

	assert.For(t).ThatActual(fetchedUser).Equals(user)

	fetchedUser = storage.GetUserByCookie(cookie)

	assert.For(t).ThatActual(fetchedUser).Equals(nilUser)

	err = storage.ConnectCookieToUser(cookie, user)

	assert.For(t).ThatActual(err).IsNil()

	fetchedUser = storage.GetUserByCookie(cookie)

	assert.For(t).ThatActual(fetchedUser).Equals(user)

	err = storage.SetPlayerForGame(game.ID(), 0, userID)

	assert.For(t).ThatActual(err).IsNil()

	ids = storage.UserIDsForGame(game.ID())

	assert.For(t).ThatActual(ids).Equals([]string{userID, ""})

	err = storage.SetPlayerForGame(game.ID(), 0, userID)
	assert.For(t).ThatActual(err).IsNil()

	otherUserID := "other-user"
	assert.For(t).ThatActual(storage.UpdateUser(&users.StorageRecord{ID: otherUserID})).IsNil()
	assert.For(t).ThatActual(storage.SetPlayerForGame(game.ID(), 0, otherUserID)).IsNotNil()
	assert.For(t).ThatActual(storage.SetPlayerForGame(game.ID(), 1, userID)).IsNotNil()

	// The storage boundary, not just an HTTP-process mutex, must arbitrate a
	// final-seat race. This protects multi-process deployments and direct
	// storage callers from overwriting a winner.
	contenders := []string{"racing-user-a", "racing-user-b"}
	for _, contender := range contenders {
		assert.For(t).ThatActual(storage.UpdateUser(&users.StorageRecord{ID: contender})).IsNil()
	}
	results := make(chan error, len(contenders))
	var ready sync.WaitGroup
	ready.Add(len(contenders))
	start := make(chan struct{})
	for _, contender := range contenders {
		go func(uid string) {
			ready.Done()
			<-start
			results <- storage.SetPlayerForGame(game.ID(), 1, uid)
		}(contender)
	}
	ready.Wait()
	close(start)
	successes := 0
	for range contenders {
		if <-results == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("final-seat race had %d successful writers; want exactly one", successes)
	}
	ids = storage.UserIDsForGame(game.ID())
	if ids[1] != contenders[0] && ids[1] != contenders[1] {
		t.Fatalf("final seat contains %q; want one of the racing users", ids[1])
	}
}

// AgentsTest does the basic tests of Agents.
func AgentsTest(factory StorageManagerFactory, testName string, connectConfig string, t *testing.T) {

	storage := factory()

	defer storage.Close()
	defer storage.CleanUp()

	if err := storage.Connect(connectConfig); err != nil {
		t.Fatal("Err connecting to storage: ", err)
	}

	manager, _ := boardgame.NewGameManager(tictactoe.NewDelegate(), storage)

	game, err := manager.NewGame(2, nil, []string{"", "ai"})

	assert.For(t).ThatActual(err).IsNil()

	refriedGame := manager.Game(game.ID())

	assert.For(t).ThatActual(refriedGame.Agents()).Equals(game.Agents())

	refriedBlob, err := storage.AgentState(game.ID(), 0)

	assert.For(t).ThatActual(err).IsNil()

	var nilBlob []byte

	assert.For(t).ThatActual(refriedBlob).Equals(nilBlob)

	blob := []byte("ThisIsABlob")

	err = storage.SaveAgentState(game.ID(), 0, blob)

	assert.For(t).ThatActual(err).IsNil()

	refriedBlob, err = storage.AgentState(game.ID(), 0)

	assert.For(t).ThatActual(err).IsNil()

	assert.For(t).ThatActual(refriedBlob).Equals(blob)

	newBlob := []byte("ThisIsANewBlob")

	err = storage.SaveAgentState(game.ID(), 0, newBlob)

	assert.For(t).ThatActual(err).IsNil()

	refriedBlob, err = storage.AgentState(game.ID(), 0)

	assert.For(t).ThatActual(err).IsNil()

	assert.For(t).ThatActual(refriedBlob).Equals(newBlob)

}

// ListingTest does the basic tests of Listing.
func ListingTest(factory StorageManagerFactory, testName string, connectConfig string, t *testing.T) {

	storage := factory()

	defer storage.Close()
	defer storage.CleanUp()

	if err := storage.Connect(connectConfig); err != nil {
		t.Fatal("Err connecting to storage: ", err)
	}

	testUser := "Foo"
	testUserOther := "Bam"
	testUserAnother := "Slam"

	storage.UpdateUser(&users.StorageRecord{
		ID: testUser,
	})

	storage.UpdateUser(&users.StorageRecord{
		ID: testUserOther,
	})

	storage.UpdateUser(&users.StorageRecord{
		ID: testUserAnother,
	})

	manager, _ := boardgame.NewGameManager(tictactoe.NewDelegate(), storage)

	agents := manager.Agents()

	agentName := ""

	if len(agents) > 0 {
		agentName = agents[0].Name()
	}

	blackjackManager, _ := boardgame.NewGameManager(blackjack.NewDelegate(), storage)

	configs := []struct {
		IsBlackjack bool
		UserZero    string
		UserOne     string
		IsAgent     []bool
		Finished    bool
		Open        bool
		Visible     bool
	}{
		//0
		//All: Yes
		//ParticipatingActive: Yes
		//ParticipatingFinished: No, not Finished
		//VisibleJoinableActive: No, testuser is player
		//VisibleActive: No, testUser is player
		//VisibleJoinableActive (No User): Yes
		//VisibleActive (No User): No, open slots
		{
			false,
			testUser,
			"",
			[]bool{false, false},
			false,
			true,
			true,
		},
		//1
		//All: Yes
		//ParticipatingActive: Yes
		//ParticipatingFinished: No, not Finished
		//VisibleJoinableActive: No, testuser is player
		//VisibleActive: No, testUser is player
		//VisibleJoinableActive (No User): Yes
		//VisibleActive (No User): No, open slots
		{
			true,
			testUser,
			"",
			[]bool{false, false},
			false,
			true,
			true,
		},
		//2
		//All: Yes
		//ParticipatingActive: No, not user
		//ParticipatingFinished: No, not user
		//VisibleJoinableActive: Yes
		//VisibleActive: No, game is joinable
		//VisibleJoinableActive (No User): Yes
		//VisibleActive (No User): No, open slots
		{
			false,
			"",
			"",
			[]bool{false, false},
			false,
			true,
			true,
		},
		//3
		//All: Yes
		//ParticipatingActive: Yes
		//ParticipatingFinished: No, not Finished
		//VisibleJoinableActive: No, testuser is player
		//VisibleActive: No, testUser is player
		//VisibleJoinableActive (No User): Yes
		//VisibleActive (No User): No, open slots
		{
			false,
			"",
			testUser,
			[]bool{false, false},
			false,
			true,
			true,
		},
		//4
		//All: Yes
		//ParticipatingActive: No, game finished
		//ParticipatingFinished: Yes
		//VisibleJoinableActive: No, testuser is player
		//VisibleActive: No, testuser is player
		//VisibleJoinableActive (No User): No, Finished
		//VisibleActive (No User): No, Finished
		{
			false,
			testUserOther,
			testUser,
			[]bool{false, false},
			true,
			false,
			false,
		},
		//5
		//All: Yes
		//ParticipatingActive: No, not player
		//ParticipatingFinished: No, not player
		//VisibleJoinableActive: No, game is not visible
		//VisibleActive: No, game is not visible
		//VisibleJoinableActive (No User): No, not visible
		//VisibleActive (No User): No, not visible
		{
			false,
			testUserOther,
			"",
			[]bool{false, false},
			false,
			false,
			false,
		},
		//6
		//All: Yes
		//ParticipatingActive: No, not player
		//ParticipatingFinished: No, not player
		//VisibleJoinableActive: No, no open slots
		//VisibleActive: Yes
		//VisibleJoinableActive (No User): No, no slots
		//VisibleActive (No User): Yes
		{
			false,
			testUserOther,
			testUserAnother,
			[]bool{false, false},
			false,
			true,
			true,
		},
		//7
		//All: Yes
		//ParticipatingActive: No, not player
		//ParticipatingFinished: No, not player
		//VisibleJoinableActive: No, not open
		//VisibleActive: Yes
		//VisibleJoinableActive (No User): No, not open
		//VisibleActive (No User): Yes
		{
			false,
			testUserOther,
			"",
			[]bool{false, false},
			false,
			false,
			true,
		},
		//8
		//All: Yes
		//ParticipatingActive: No, not player
		//ParticipatingFinished: No, not player
		//VisibleJoinableActive: No no slots (one player, one agent)
		//VisibleActive: Yes
		//VisibleJoinableActive (No User): No, no slots
		//VisibleActive (No User): Yes
		{
			false,
			testUserOther,
			"",
			[]bool{false, true},
			false,
			true,
			true,
		},
	}

	goldenRecords := make([]*extendedgame.CombinedStorageRecord, len(configs))

	for i, config := range configs {

		var game *boardgame.Game
		var err error

		var agents []string
		for _, isAgent := range config.IsAgent {
			name := ""
			if isAgent {
				name = agentName
			}
			agents = append(agents, name)
		}

		if config.IsBlackjack {
			game, err = blackjackManager.NewGame(2, nil, agents)
		} else {
			game, err = manager.NewGame(2, nil, agents)
		}

		if err != nil {
			t.Fatal("Couldn't create game: " + err.Error())
		}
		if config.UserZero != "" {
			if err := storage.SetPlayerForGame(game.ID(), 0, config.UserZero); err != nil {
				t.Error("Couldn't store user: " + err.Error())
			}
		}
		if config.UserOne != "" {
			if err := storage.SetPlayerForGame(game.ID(), 1, config.UserOne); err != nil {
				t.Error("Couldn't store user: " + err.Error())
			}
		}
		eGame, err := storage.ExtendedGame(game.ID())
		if err != nil {
			t.Fatal("Couldn't get extended game info: " + err.Error())
		}
		eGame.Open = config.Open
		eGame.Visible = config.Visible
		storage.UpdateExtendedGame(game.ID(), eGame)
		if config.Finished {
			gameRec, err := storage.Game(game.ID())
			if err != nil {
				t.Fatal("Couldn't get gameass: " + err.Error())
			}
			gameRec.Finished = true
			gameRec.Version++
			err = storage.SaveGameAndCurrentState(gameRec, game.CurrentState().StorageRecord(), nil)
			if err != nil {
				t.Fatal("Couldn't save the game: " + err.Error())
			}
		}

		goldenRecords[i], err = storage.CombinedGame(game.ID())

		if err != nil {
			t.Fatal("Couldn't get combined record: ", err.Error())
		}
	}

	expectations := []struct {
		list     listing.Type
		user     string
		gameType string
		result   []int
	}{
		{
			listing.All,
			"",
			"",
			[]int{0, 1, 2, 3, 4, 5, 6, 7, 8},
		},
		{
			listing.ParticipatingActive,
			testUser,
			"",
			[]int{0, 1, 3},
		},
		{
			listing.ParticipatingActive,
			"",
			"",
			[]int{},
		},
		{
			listing.ParticipatingFinished,
			testUser,
			"",
			[]int{4},
		},
		{
			listing.ParticipatingFinished,
			"",
			"",
			[]int{},
		},
		{
			listing.VisibleJoinableActive,
			testUser,
			"",
			[]int{2},
		},
		{
			listing.VisibleJoinableActive,
			"",
			"",
			[]int{0, 1, 2, 3},
		},
		{
			listing.VisibleActive,
			testUser,
			"",
			[]int{6, 7, 8},
		},
		{
			listing.VisibleActive,
			"",
			"",
			[]int{6, 7, 8},
		},
		{
			listing.ParticipatingActive,
			testUser,
			"tictactoe",
			[]int{0, 3},
		},
	}

	for i, expectation := range expectations {
		games := storage.ListGames(10, expectation.list, expectation.user, expectation.gameType)

		golden := make([]*extendedgame.CombinedStorageRecord, len(expectation.result))

		for i, index := range expectation.result {
			golden[i] = goldenRecords[index]
		}

		sort.Slice(games, func(i, j int) bool {
			return games[i].ID < games[j].ID
		})
		sort.Slice(golden, func(i, j int) bool {
			return golden[i].ID < golden[j].ID
		})

		if len(games) == 0 && len(golden) == 0 {
			//For some reason assert thinks that two that are both len(0) are not the same, even when they are.
			continue
		}
		if !assert.For(t, i).ThatActual(games).Equals(golden).Passed() {
			//The Diff for when they aren't the same isn't very good, so do our own.
			log.Println("Games")
			for i, item := range games {
				log.Println(i, item, storage.UserIDsForGame(item.ID))
			}
			log.Println("Golden")
			for i, item := range golden {
				log.Println(i, item, storage.UserIDsForGame(item.ID))
			}

		}
	}

}

func compareJSONObjects(in []byte, golden []byte, message string, t *testing.T) {

	//recreated in boardgame/state_test.go

	var deserializedIn interface{}
	var deserializedGolden interface{}

	json.Unmarshal(in, &deserializedIn)
	json.Unmarshal(golden, &deserializedGolden)

	if deserializedIn == nil {
		t.Error("In didn't deserialize", message)
	}

	if deserializedGolden == nil {
		t.Error("Golden didn't deserialize", message)
	}

	if !reflect.DeepEqual(deserializedIn, deserializedGolden) {
		t.Error("Got wrong json.", message, "Got", string(in), "wanted", string(golden))
	}
}
