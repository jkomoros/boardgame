package boardgame

import (
	"bytes"
	"encoding/json"
	stderrors "errors"
	"strings"
	"testing"
)

// revisionedTestDelegate is a test delegate that declares a stored revision.
type revisionedTestDelegate struct {
	*testGameDelegate
	revision int
}

func (r *revisionedTestDelegate) StoredRevision() int { return r.revision }

// revisionStampingStorage stands in for the stamping that a later release
// adds: what it stores is exactly what the engine wrote (never stamped), and
// what it returns is stamped with revision, as if it had been written that
// way. Without it a delegate declaring a non-zero revision could not reload
// its own unstamped saves. stateRevisions and moveRevisions override the stamp
// for single versions.
type revisionStampingStorage struct {
	*testStorageManager
	t              *testing.T
	revision       int
	stateRevisions map[int]int
	moveRevisions  map[int]int
}

func (r *revisionStampingStorage) State(gameID string, version int) (StateStorageRecord, error) {
	record, err := r.testStorageManager.State(gameID, version)
	if err != nil {
		return nil, err
	}
	revision := r.revision
	if override, ok := r.stateRevisions[version]; ok {
		revision = override
	}
	if revision == 0 {
		return record, nil
	}
	return stampedStoredState(r.t, record, revision), nil
}

func (r *revisionStampingStorage) stampMove(record *MoveStorageRecord) *MoveStorageRecord {
	if record == nil {
		return nil
	}
	stamped := *record
	stamped.Revision = r.revision
	if override, ok := r.moveRevisions[record.Version]; ok {
		stamped.Revision = override
	}
	return &stamped
}

func (r *revisionStampingStorage) Move(gameID string, version int) (*MoveStorageRecord, error) {
	record, err := r.testStorageManager.Move(gameID, version)
	if err != nil {
		return nil, err
	}
	return r.stampMove(record), nil
}

func (r *revisionStampingStorage) Moves(gameID string, fromVersion, toVersion int) ([]*MoveStorageRecord, error) {
	records, err := r.testStorageManager.Moves(gameID, fromVersion, toVersion)
	if err != nil {
		return nil, err
	}
	for i, record := range records {
		records[i] = r.stampMove(record)
	}
	return records, nil
}

// revisionedTimerTestGame returns a game with an active durable timer, whose
// delegate declares the given stored revision and whose storage is a
// revisionStampingStorage at that revision.
func revisionedTimerTestGame(t *testing.T, revision int) (*GameManager, *Game) {
	t.Helper()
	delegate := &revisionedTestDelegate{testGameDelegate: durableTimerTestDelegate(), revision: revision}
	storage := &revisionStampingStorage{
		testStorageManager: newTestStorageManager(), t: t, revision: revision,
		stateRevisions: make(map[int]int), moveRevisions: make(map[int]int),
	}
	manager, err := NewGameManager(delegate, storage)
	if err != nil {
		t.Fatal(err)
	}
	manager.Internals().UseManualTimers()
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatal(err)
	}
	if err := <-game.ProposeMove(game.MoveByName("Start Durable Timer"), AdminPlayerIndex); err != nil {
		t.Fatal(err)
	}
	return manager, game
}

// editStoredState decodes a stored state envelope, lets edit change it, and
// encodes it again.
func editStoredState(t *testing.T, record StateStorageRecord, edit func(envelope map[string]interface{})) StateStorageRecord {
	t.Helper()
	var envelope map[string]interface{}
	if err := json.Unmarshal(record, &envelope); err != nil {
		t.Fatal(err)
	}
	edit(envelope)
	result, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func stampedStoredState(t *testing.T, record StateStorageRecord, revision int) StateStorageRecord {
	t.Helper()
	return editStoredState(t, record, func(envelope map[string]interface{}) {
		envelope["Revision"] = revision
	})
}

// stampTimerMoves sets the revision carried by every embedded timer move.
func stampTimerMoves(t *testing.T, record StateStorageRecord, revision int) StateStorageRecord {
	t.Helper()
	stamped := 0
	result := editStoredState(t, record, func(envelope map[string]interface{}) {
		timers, _ := envelope["Timers"].([]interface{})
		for _, raw := range timers {
			timer, _ := raw.(map[string]interface{})
			move, ok := timer["Move"].(map[string]interface{})
			if !ok {
				continue
			}
			move["Revision"] = revision
			stamped++
		}
	})
	if stamped == 0 {
		t.Fatal("the stored state had no timer with an embedded move")
	}
	return result
}

// requireStoredRevisionError asserts err is a StoredRevisionError with the
// given reason, kind and revisions, and returns it.
func requireStoredRevisionError(t *testing.T, err error, reason error, kind StoredRecordKind, stored, binary int) *StoredRevisionError {
	t.Helper()
	if err == nil {
		t.Fatalf("got no error; want %v", reason)
	}
	var revisionErr *StoredRevisionError
	if !stderrors.As(err, &revisionErr) {
		t.Fatalf("error %q is not a StoredRevisionError", err)
	}
	if !stderrors.Is(err, reason) {
		t.Fatalf("error %q does not match %q", err, reason)
	}
	for _, other := range []error{ErrStoredRevisionNewer, ErrStoredRevisionNoMigration, ErrStoredRevisionInvalid} {
		if other != reason && stderrors.Is(err, other) {
			t.Fatalf("error %q also matches %q", err, other)
		}
	}
	if revisionErr.Kind != kind {
		t.Errorf("kind was %q; want %q", revisionErr.Kind, kind)
	}
	if revisionErr.StoredRevision != stored || revisionErr.BinaryRevision != binary {
		t.Errorf("revisions were stored %d, binary %d; want stored %d, binary %d",
			revisionErr.StoredRevision, revisionErr.BinaryRevision, stored, binary)
	}
	return revisionErr
}

func TestStoredRevisionOfDelegate(t *testing.T) {
	manager, _ := durableTimerTestGame(t, newTestStorageManager())
	if got := manager.storedRevision(); got != 0 {
		t.Errorf("a delegate without StoredRevision had revision %d; want 0", got)
	}
	manager, _ = revisionedTimerTestGame(t, 4)
	if got := manager.storedRevision(); got != 4 {
		t.Errorf("declared revision was %d; want 4", got)
	}
	negative := &revisionedTestDelegate{testGameDelegate: durableTimerTestDelegate(), revision: -1}
	if _, err := NewGameManager(negative, newTestStorageManager()); err == nil {
		t.Error("a delegate declaring a negative stored revision was accepted")
	}
}

func TestStoredStateRevisionGuard(t *testing.T) {
	tests := []struct {
		description string
		binary      int
		stored      int
		reason      error
	}{
		{"unstamped state, delegate without revisions", 0, 0, nil},
		{"newer than a delegate without revisions", 0, 1, ErrStoredRevisionNewer},
		{"negative, delegate without revisions", 0, -1, ErrStoredRevisionInvalid},
		{"same revision", 2, 2, nil},
		{"newer than the binary", 2, 3, ErrStoredRevisionNewer},
		{"older than the binary", 2, 1, ErrStoredRevisionNoMigration},
		{"unstamped, older than the binary", 2, 0, ErrStoredRevisionNoMigration},
		{"negative", 2, -1, ErrStoredRevisionInvalid},
	}
	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			manager, game := revisionedTimerTestGame(t, test.binary)
			record := game.CurrentState().StorageRecord()
			if bytes.Contains(record, []byte("Revision")) {
				t.Fatal("the engine wrote a revision")
			}
			if test.stored != 0 {
				record = stampedStoredState(t, record, test.stored)
			}
			result, err := manager.stateFromRecord(record, game.Version())
			if test.reason == nil {
				if err != nil {
					t.Fatalf("load failed: %v", err)
				}
				if result == nil {
					t.Fatal("load returned no state")
				}
				return
			}
			if result != nil {
				t.Error("a refused load still returned a state")
			}
			revisionErr := requireStoredRevisionError(t, err, test.reason, StoredRecordState, test.stored, test.binary)
			if revisionErr.GameType != manager.Delegate().Name() || revisionErr.Version != game.Version() {
				t.Errorf("error named game type %q version %d; want %q version %d",
					revisionErr.GameType, revisionErr.Version, manager.Delegate().Name(), game.Version())
			}
			for _, want := range []string{manager.Delegate().Name(), "state", "version"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
		})
	}
}

func TestStoredStateRevisionErrorNamesGame(t *testing.T) {
	manager, game := revisionedTimerTestGame(t, 0)
	storage := manager.Storage().(*revisionStampingStorage)
	storage.stateRevisions[game.Version()] = 7

	if state := game.State(game.Version()); state != nil {
		t.Fatal("a state newer than the binary was loaded")
	}
	// Game.State reports failure as nil, so check the error it logs directly.
	record, err := storage.State(game.ID(), game.Version())
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.stateFromRecord(record, game.Version())
	stampStoredRevisionGameID(err, game.ID())
	revisionErr := requireStoredRevisionError(t, err, ErrStoredRevisionNewer, StoredRecordState, 7, 0)
	if revisionErr.GameID != game.ID() || !strings.Contains(err.Error(), game.ID()) {
		t.Errorf("error %q does not name game %q", err, game.ID())
	}
}

func TestStoredMoveRevisionGuard(t *testing.T) {
	tests := []struct {
		description string
		binary      int
		stored      int
		reason      error
	}{
		{"unstamped move, delegate without revisions", 0, 0, nil},
		{"newer than a delegate without revisions", 0, 1, ErrStoredRevisionNewer},
		{"negative, delegate without revisions", 0, -1, ErrStoredRevisionInvalid},
		{"same revision", 2, 2, nil},
		{"newer than the binary", 2, 3, ErrStoredRevisionNewer},
		{"older than the binary", 2, 1, ErrStoredRevisionNoMigration},
		{"unstamped, older than the binary", 2, 0, ErrStoredRevisionNoMigration},
		{"negative", 2, -1, ErrStoredRevisionInvalid},
	}
	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			manager, game := revisionedTimerTestGame(t, test.binary)
			storage := manager.Storage().(*revisionStampingStorage)
			version := game.Version()
			storage.moveRevisions[version] = test.stored
			record, err := storage.Move(game.ID(), version)
			if err != nil || record == nil {
				t.Fatalf("no stored move to test with: %v", err)
			}
			game.cachedHistoricalMoves.Store(nil)

			move, err := game.Move(version)
			records := game.MoveRecords(version)
			if test.reason == nil {
				if err != nil {
					t.Fatalf("load failed: %v", err)
				}
				if move == nil || move.Info().Name() != record.Name {
					t.Fatal("load did not return the stored move")
				}
				if len(records) != version {
					t.Fatalf("got %d move records; want %d", len(records), version)
				}
				return
			}
			if move != nil {
				t.Error("a refused load still returned a move")
			}
			if records != nil {
				t.Error("uninflated move records were returned despite a refused revision")
			}
			revisionErr := requireStoredRevisionError(t, err, test.reason, StoredRecordMove, test.stored, test.binary)
			if revisionErr.GameType != manager.Delegate().Name() || revisionErr.GameID != game.ID() || revisionErr.Version != version {
				t.Errorf("error named %q game %q version %d; want %q game %q version %d",
					revisionErr.GameType, revisionErr.GameID, revisionErr.Version,
					manager.Delegate().Name(), game.ID(), version)
			}
			for _, want := range []string{manager.Delegate().Name(), game.ID(), "move"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
			if _, err := manager.Internals().InflateMoveStorageRecord(record, game); !stderrors.Is(err, test.reason) {
				t.Errorf("InflateMoveStorageRecord returned %v; want %v", err, test.reason)
			}
		})
	}
}

func TestTimerMoveInheritsEnvelopeRevision(t *testing.T) {
	manager, game := revisionedTimerTestGame(t, 2)
	version := game.Version()
	unstamped := game.CurrentState().StorageRecord()

	// The embedded move carries no revision of its own on disk.
	loaded, err := manager.stateFromRecord(stampedStoredState(t, unstamped, 2), version)
	if err != nil {
		t.Fatal(err)
	}
	gameState, _ := concreteStates(loaded)
	restored := gameState.Timer.(*timer)
	if restored.Move == nil || restored.Move.Revision != 2 {
		t.Fatalf("embedded timer move did not inherit the envelope's revision: %+v", restored.Move)
	}
	loaded.game = game
	if _, err := restored.Move.inflateForState(game, loaded); err != nil {
		t.Fatalf("embedded timer move at the envelope's revision did not inflate: %v", err)
	}
	if bytes.Contains(loaded.StorageRecord(), []byte("Revision")) {
		t.Error("a revision was written to storage for an embedded timer move")
	}

	// An embedded move that repeats its envelope's revision is fine.
	if _, err := manager.stateFromRecord(stampTimerMoves(t, stampedStoredState(t, unstamped, 2), 2), version); err != nil {
		t.Fatalf("embedded move agreeing with its envelope was refused: %v", err)
	}

	// One that disagrees with its envelope, either way, or is negative, is not.
	for _, embedded := range []int{1, 3, -1} {
		_, err := manager.stateFromRecord(stampTimerMoves(t, stampedStoredState(t, unstamped, 2), embedded), version)
		requireStoredRevisionError(t, err, ErrStoredRevisionInvalid, StoredRecordTimerMove, embedded, 2)
	}

	// A newer or older envelope is refused as a whole, embedded moves included.
	_, err = manager.stateFromRecord(stampedStoredState(t, unstamped, 3), version)
	requireStoredRevisionError(t, err, ErrStoredRevisionNewer, StoredRecordState, 3, 2)
	_, err = manager.stateFromRecord(unstamped, version)
	requireStoredRevisionError(t, err, ErrStoredRevisionNoMigration, StoredRecordState, 0, 2)
}

func TestTimerMoveRevisionGuardWithoutRevisions(t *testing.T) {
	manager, game := revisionedTimerTestGame(t, 0)
	unstamped := game.CurrentState().StorageRecord()
	for _, embedded := range []int{1, -1} {
		_, err := manager.stateFromRecord(stampTimerMoves(t, unstamped, embedded), game.Version())
		requireStoredRevisionError(t, err, ErrStoredRevisionInvalid, StoredRecordTimerMove, embedded, 0)
	}
}

func TestTimerMoveRevisionGuardWhenFiring(t *testing.T) {
	for _, test := range []struct {
		description string
		embedded    int
		reason      error
	}{
		{"newer", 3, ErrStoredRevisionNewer},
		{"older", 1, ErrStoredRevisionNoMigration},
		{"negative", -1, ErrStoredRevisionInvalid},
	} {
		t.Run(test.description, func(t *testing.T) {
			manager, game := revisionedTimerTestGame(t, 2)
			version := game.Version()
			gameState, _ := concreteStates(game.CurrentState())
			gameState.Timer.(*timer).Move.Revision = test.embedded

			fired, err := manager.timers.ForceNextTimerWithError()
			if !fired {
				t.Fatal("the durable timer was not scheduled")
			}
			requireStoredRevisionError(t, err, test.reason, StoredRecordMove, test.embedded, 2)
			if game.Version() != version {
				t.Fatal("a timer move at a refused revision advanced the game")
			}
		})
	}
}

func TestTimerStartedInMemoryFiresAtDeclaredRevision(t *testing.T) {
	manager, game := revisionedTimerTestGame(t, 2)
	version := game.Version()
	fired, err := manager.timers.ForceNextTimerWithError()
	if !fired || err != nil {
		t.Fatalf("timer started by this binary did not fire: fired %v, err %v", fired, err)
	}
	if game.Version() != version+1 {
		t.Fatalf("timer completion left the game at version %d; want %d", game.Version(), version+1)
	}
}

// Nothing writes a stamp yet, so what is stored is exactly what was stored
// before revisions existed, whether or not the delegate declares one.
func TestStoredRevisionIsNeverWritten(t *testing.T) {
	for _, revision := range []int{0, 2} {
		manager, game := revisionedTimerTestGame(t, revision)
		storage := manager.Storage().(*revisionStampingStorage).testStorageManager
		for version, record := range storage.states[game.ID()] {
			if bytes.Contains(record, []byte("Revision")) {
				t.Errorf("delegate revision %d: stored state %d carries a revision: %s", revision, version, record)
			}
		}
		if len(storage.moves[game.ID()]) == 0 {
			t.Fatal("no stored moves to check")
		}
		for version, move := range storage.moves[game.ID()] {
			if move == nil {
				continue
			}
			blob, err := json.Marshal(move)
			if err != nil {
				t.Fatal(err)
			}
			if move.Revision != 0 || bytes.Contains(blob, []byte("Revision")) {
				t.Errorf("delegate revision %d: stored move %d carries a revision: %s", revision, version, blob)
			}
		}
		for _, player := range []PlayerIndex{0, ObserverPlayerIndex, AdminPlayerIndex} {
			viewerJSON, err := game.JSONForPlayer(player, nil)
			if err != nil {
				t.Fatal(err)
			}
			blob, err := json.Marshal(viewerJSON)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(blob, []byte("Revision")) {
				t.Errorf("delegate revision %d: viewer JSON for player %d carries a revision", revision, player)
			}
		}
	}
}

// The encoding of a move record at revision zero is byte-for-byte what it was
// before the field existed.
func TestMoveStorageRecordEncodingUnchangedAtRevisionZero(t *testing.T) {
	record := MoveStorageRecord{Name: "Test", Version: 3, Initiator: 2, Phase: 1, Proposer: 1, Blob: json.RawMessage(`{"A":1}`)}
	blob, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"Name":"Test","Version":3,"Initiator":2,"Phase":1,"Proposer":1,"Timestamp":"0001-01-01T00:00:00Z","Blob":{"A":1}}`
	if string(blob) != want {
		t.Errorf("revision zero record encoded as\n%s\nwant\n%s", blob, want)
	}
	record.Revision = 5
	blob, err = json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	var decoded MoveStorageRecord
	if err := json.Unmarshal(blob, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Revision != 5 {
		t.Errorf("revision round-tripped as %d; want 5", decoded.Revision)
	}
}
