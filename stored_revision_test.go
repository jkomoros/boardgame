package boardgame

import (
	"bytes"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// The migrating test game is the ordinary test game, taken to be at stored
// revision 2, with this history:
//
//   - Revision 0 stored a player's Score as Points, and had no MyIntSlice.
//   - Revision 1 renamed Points to Score, and added MyIntSlice, which games
//     stored earlier get as [7, 7].
//   - Revision 2 renamed the moves "Legacy Test" to "Test" and "Legacy Draw"
//     to "Draw Card", and Test's property Increment to ScoreIncrement.
//
// migratingTestDelegate carries the migrations; ageStoredGame rewrites what a
// storage manager holds into what a binary at an older revision stored.
type migratingTestDelegate struct {
	*testGameDelegate
	revision int
	// failState and failMove, when not negative, make that step fail.
	failState, failMove int
	// panicState, when not negative, makes that state step panic.
	panicState int
	// corruptState, when set, runs after a successful state step.
	corruptState func(raw *RawState)
}

var errTestMigration = stderrors.New("deliberate migration failure")

var legacyMoveNames = map[string]string{"Legacy Test": "Test", "Legacy Draw": "Draw Card"}

func (m *migratingTestDelegate) StoredRevision() int { return m.revision }

func (m *migratingTestDelegate) MigrateState(from int, raw *RawState) error {
	if from == m.failState {
		return errTestMigration
	}
	if from == m.panicState {
		panic("deliberate migration panic")
	}
	switch from {
	case 0:
		for _, player := range raw.Players {
			if points, ok := player["Points"]; ok {
				player["Score"] = points
				delete(player, "Points")
			}
		}
		if _, ok := raw.Game["MyIntSlice"]; !ok {
			raw.Game["MyIntSlice"] = json.RawMessage(`[7,7]`)
		}
	case 1:
		// Revision 2 changed only moves.
	default:
		return fmt.Errorf("no state migration from revision %d", from)
	}
	if m.corruptState != nil {
		m.corruptState(raw)
	}
	return nil
}

func (m *migratingTestDelegate) MigrateMove(from int, move *RawMove) error {
	if from == m.failMove {
		return errTestMigration
	}
	switch from {
	case 0:
		// Revision 1 changed only state.
	case 1:
		if current, ok := legacyMoveNames[move.Name]; ok {
			move.Name = current
		}
		if increment, ok := move.Properties["Increment"]; ok {
			move.Properties["ScoreIncrement"] = increment
			delete(move.Properties, "Increment")
		}
	default:
		return fmt.Errorf("no move migration from revision %d", from)
	}
	return nil
}

func newMigratingTestDelegate(revision int) *migratingTestDelegate {
	return &migratingTestDelegate{
		testGameDelegate: durableTimerTestDelegate(), revision: revision,
		failState: -1, failMove: -1, panicState: -1,
	}
}

func migratingTestManager(t *testing.T, delegate GameDelegate, storage StorageManager) *GameManager {
	t.Helper()
	manager, err := NewGameManager(delegate, storage)
	if err != nil {
		t.Fatal(err)
	}
	manager.Internals().UseManualTimers()
	return manager
}

// migratingTestGame plays a short game at stored revision 2: the first
// player scores 3 with a Test move, and then a durable timer is started.
func migratingTestGame(t *testing.T, storage *testStorageManager) (*GameManager, *Game) {
	t.Helper()
	manager := migratingTestManager(t, newMigratingTestDelegate(2), storage)
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatal(err)
	}
	move := game.MoveByName("Test").(*testMove)
	move.ScoreIncrement = 3
	if err := <-game.ProposeMove(move, game.CurrentState().CurrentPlayerIndex()); err != nil {
		t.Fatal(err)
	}
	if err := <-game.ProposeMove(game.MoveByName("Start Durable Timer"), AdminPlayerIndex); err != nil {
		t.Fatal(err)
	}
	return manager, game
}

// agedMoveRecord returns a stored move as a binary at revision stored it.
func agedMoveRecord(t *testing.T, record *MoveStorageRecord, revision int) *MoveStorageRecord {
	t.Helper()
	if record == nil {
		return nil
	}
	aged := *record
	aged.Revision = revision
	if revision < 2 {
		for legacy, current := range legacyMoveNames {
			if aged.Name == current {
				aged.Name = legacy
			}
		}
		var properties map[string]json.RawMessage
		if err := json.Unmarshal(aged.Blob, &properties); err != nil {
			t.Fatal(err)
		}
		if increment, ok := properties["ScoreIncrement"]; ok {
			properties["Increment"] = increment
			delete(properties, "ScoreIncrement")
		}
		blob, err := json.Marshal(properties)
		if err != nil {
			t.Fatal(err)
		}
		aged.Blob = blob
	}
	return &aged
}

// agedStoredState returns a stored state as a binary at revision stored it.
func agedStoredState(t *testing.T, record StateStorageRecord, revision int) StateStorageRecord {
	t.Helper()
	return editStoredState(t, record, func(envelope map[string]interface{}) {
		delete(envelope, "Revision")
		if revision != 0 {
			envelope["Revision"] = revision
		}
		if revision < 2 {
			timers, _ := envelope["Timers"].([]interface{})
			for _, raw := range timers {
				move, ok := raw.(map[string]interface{})["Move"].(map[string]interface{})
				if !ok {
					continue
				}
				for legacy, current := range legacyMoveNames {
					if move["Name"] == current {
						move["Name"] = legacy
					}
				}
			}
		}
		if revision < 1 {
			for _, raw := range envelope["Players"].([]interface{}) {
				player := raw.(map[string]interface{})
				player["Points"] = player["Score"]
				delete(player, "Score")
			}
			delete(envelope["Game"].(map[string]interface{}), "MyIntSlice")
		}
	})
}

// ageStoredGame rewrites every stored state and move of a game, in place, as
// a binary at revision stored them.
func ageStoredGame(t *testing.T, storage *testStorageManager, gameID string, revision int) {
	t.Helper()
	for version, record := range storage.states[gameID] {
		storage.states[gameID][version] = agedStoredState(t, record, revision)
	}
	for version, record := range storage.moves[gameID] {
		storage.moves[gameID][version] = agedMoveRecord(t, record, revision)
	}
}

// storedGameSnapshot is everything stored for a game, for checking that
// reading it does not change it.
func storedGameSnapshot(t *testing.T, storage *testStorageManager, gameID string, upToVersion int) string {
	t.Helper()
	var result strings.Builder
	for version := 0; version <= upToVersion; version++ {
		fmt.Fprintf(&result, "%d: %s\n", version, storage.states[gameID][version])
		if move := storage.moves[gameID][version]; move != nil {
			blob, err := json.Marshal(move)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&result, "%d move: %s\n", version, blob)
		}
	}
	return result.String()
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
	for _, other := range []error{ErrStoredRevisionNewer, ErrStoredRevisionMigrationFailed, ErrStoredRevisionInvalid} {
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

func TestStoredRevisionsDeclaration(t *testing.T) {
	manager, _ := durableTimerTestGame(t, newTestStorageManager())
	if got := manager.storedRevision(); got != 0 {
		t.Errorf("a delegate without StoredRevision had revision %d; want 0", got)
	}
	manager = migratingTestManager(t, newMigratingTestDelegate(2), newTestStorageManager())
	if got := manager.storedRevision(); got != 2 {
		t.Errorf("declared revision was %d; want 2", got)
	}
	if _, err := NewGameManager(newMigratingTestDelegate(-1), newTestStorageManager()); err == nil {
		t.Error("a delegate declaring a negative stored revision was accepted")
	}

	// Declaring a revision without the hooks to migrate up to it is refused;
	// declaring revision zero that way is fine.
	if _, err := NewGameManager(&declaringOnlyTestDelegate{durableTimerTestDelegate(), 1}, newTestStorageManager()); err == nil {
		t.Error("a delegate declaring a stored revision without migration hooks was accepted")
	} else if !strings.Contains(err.Error(), "StoredRevisions") {
		t.Errorf("error %q does not say what to implement", err)
	}
	if _, err := NewGameManager(&declaringOnlyTestDelegate{durableTimerTestDelegate(), 0}, newTestStorageManager()); err != nil {
		t.Errorf("a delegate declaring stored revision zero without hooks was refused: %v", err)
	}
}

// declaringOnlyTestDelegate implements StoredRevisionDelegate but not the
// migration hooks.
type declaringOnlyTestDelegate struct {
	*testGameDelegate
	revision int
}

func (d *declaringOnlyTestDelegate) StoredRevision() int { return d.revision }

// (a) A game stored at each older revision loads with its values intact.
func TestGameStoredAtOlderRevisionLoads(t *testing.T) {
	for _, stored := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("stored at revision %d", stored), func(t *testing.T) {
			storage := newTestStorageManager()
			original, game := migratingTestGame(t, storage)
			gameID, version := game.ID(), game.Version()
			scorer := game.State(0).CurrentPlayerIndex()
			original.freezeGame(game)
			ageStoredGame(t, storage, gameID, stored)
			before := storedGameSnapshot(t, storage, gameID, version)

			manager := migratingTestManager(t, newMigratingTestDelegate(2), storage)
			loaded := manager.ModifiableGame(gameID)
			if loaded == nil {
				t.Fatal("the stored game did not load")
			}
			if loaded.Version() != version {
				t.Fatalf("loaded at version %d; want %d", loaded.Version(), version)
			}
			gameState, players := concreteStates(loaded.CurrentState())
			if gameState == nil {
				t.Fatal("the current state did not load")
			}
			// The renamed player property kept its value.
			if got := players[scorer].Score; got != 3 {
				t.Errorf("player %d has score %d after loading; want 3", scorer, got)
			}
			// The added game property has its default only where it was absent.
			wantSlice := []int{}
			if stored < 1 {
				wantSlice = []int{7, 7}
			}
			if !reflect.DeepEqual(append([]int{}, gameState.MyIntSlice...), wantSlice) {
				t.Errorf("MyIntSlice is %v after loading; want %v", gameState.MyIntSlice, wantSlice)
			}
			if !gameState.Timer.Active() {
				t.Error("the durable timer is not active after loading")
			}

			// The renamed move, and its renamed property, load.
			move, err := loaded.Move(1)
			if err != nil {
				t.Fatal(err)
			}
			if move.Info().Name() != "Test" || move.(*testMove).ScoreIncrement != 3 {
				t.Errorf("move 1 loaded as %q with increment %d; want Test with 3", move.Info().Name(), move.(*testMove).ScoreIncrement)
			}

			// Reading never rewrites what is stored.
			if after := storedGameSnapshot(t, storage, gameID, version); after != before {
				t.Errorf("loading changed what is stored:\n%s\nwas\n%s", after, before)
			}
		})
	}
}

// (b) and (c): a history that crosses a revision bump reads as one history,
// and a live game converges: what it stores next is at the current revision.
func TestMixedRevisionHistoryAndConvergence(t *testing.T) {
	storage := newTestStorageManager()
	original, game := migratingTestGame(t, storage)
	gameID, oldVersion := game.ID(), game.Version()
	scorer := game.State(0).CurrentPlayerIndex()
	original.freezeGame(game)
	ageStoredGame(t, storage, gameID, 0)
	before := storedGameSnapshot(t, storage, gameID, oldVersion)

	manager := migratingTestManager(t, newMigratingTestDelegate(2), storage)
	loaded := manager.ModifiableGame(gameID)
	if loaded == nil {
		t.Fatal("the stored game did not load")
	}
	move := loaded.MoveByName("Test").(*testMove)
	move.ScoreIncrement = 1
	secondScorer := loaded.CurrentState().CurrentPlayerIndex()
	if secondScorer == scorer {
		t.Fatal("fixture expected the turn to have passed")
	}
	if err := <-loaded.ProposeMove(move, secondScorer); err != nil {
		t.Fatal(err)
	}
	// A fix-up move may follow, so the head is at least one version on.
	head := loaded.Version()
	if head <= oldVersion {
		t.Fatalf("the game is at version %d; want more than %d", head, oldVersion)
	}

	// The old rows are exactly as they were; the new ones are stamped current.
	if after := storedGameSnapshot(t, storage, gameID, oldVersion); after != before {
		t.Errorf("playing on rewrote older rows:\n%s\nwas\n%s", after, before)
	}
	for version := oldVersion + 1; version <= head; version++ {
		var envelope struct{ Revision int }
		if err := json.Unmarshal(storage.states[gameID][version], &envelope); err != nil {
			t.Fatal(err)
		}
		if envelope.Revision != 2 {
			t.Errorf("new state %d is stamped revision %d; want 2", version, envelope.Revision)
		}
		if got := storage.moves[gameID][version]; got.Revision != 2 {
			t.Errorf("new move %d is stored at revision %d; want 2", version, got.Revision)
		}
	}
	if got := storage.moves[gameID][oldVersion+1]; got.Name != "Test" {
		t.Errorf("the new move is stored as %q; want Test", got.Name)
	}
	if got := storage.moves[gameID][1]; got.Revision != 0 || got.Name != "Legacy Test" {
		t.Errorf("the old move is stored as %q at revision %d; want Legacy Test at 0", got.Name, got.Revision)
	}

	// Uninflated records across the bump all read at the current revision,
	// from a cold cache and from the one the writer extends.
	for _, fresh := range []bool{false, true} {
		reader := loaded
		if fresh {
			reader = manager.Game(gameID)
		}
		records := reader.MoveRecords(0)
		if len(records) != head {
			t.Fatalf("got %d move records; want %d", len(records), head)
		}
		wantNames := []string{"Test", "Advance Current Player", "Start Durable Timer", "Test"}
		for i, record := range records {
			if record.Revision != 2 || strings.Contains(record.Name, "Legacy") {
				t.Errorf("move record %d (fresh %v) is %q at revision %d; want the current name at 2", i+1, fresh, record.Name, record.Revision)
			}
			if i < len(wantNames) && record.Name != wantNames[i] {
				t.Errorf("move record %d (fresh %v) is %q; want %q", i+1, fresh, record.Name, wantNames[i])
			}
		}
		for version := 1; version <= len(wantNames); version++ {
			inflated, err := reader.Move(version)
			if err != nil {
				t.Fatalf("move %d: %v", version, err)
			}
			if inflated.Info().Name() != wantNames[version-1] {
				t.Errorf("move %d inflated as %q; want %q", version, inflated.Info().Name(), wantNames[version-1])
			}
		}
		// Client move metadata is built from a raw stored record.
		raw, err := storage.Move(gameID, 1)
		if err != nil {
			t.Fatal(err)
		}
		moveJSON, err := reader.MoveJSONForPlayer(AdminPlayerIndex, raw)
		if err != nil {
			t.Fatal(err)
		}
		blob, err := json.Marshal(moveJSON)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(blob), "Legacy") || strings.Contains(string(blob), "Revision") {
			t.Errorf("client move JSON shows stored-only details: %s", blob)
		}
	}

	// Historical states on both sides of the bump load in the current shape.
	for version, want := range map[int][2]int{0: {0, 0}, 1: {3, 0}, oldVersion: {3, 0}, oldVersion + 1: {3, 1}, head: {3, 1}} {
		state := loaded.State(version)
		if state == nil {
			t.Fatalf("historical state %d did not load", version)
		}
		gameState, players := concreteStates(state)
		if got := [2]int{players[scorer].Score, players[secondScorer].Score}; got != want {
			t.Errorf("state %d has scores %v; want %v", version, got, want)
		}
		if !reflect.DeepEqual(append([]int{}, gameState.MyIntSlice...), []int{7, 7}) {
			t.Errorf("state %d has MyIntSlice %v; want [7 7]", version, gameState.MyIntSlice)
		}
	}
}

// (d) A durable timer stored at an older revision is rediscovered, its
// completion move is migrated, and it fires.
func TestDurableTimerStoredAtOlderRevisionFires(t *testing.T) {
	for _, stored := range []int{0, 1} {
		t.Run(fmt.Sprintf("stored at revision %d", stored), func(t *testing.T) {
			storage := newTestStorageManager()
			original, game := migratingTestGame(t, storage)
			gameID, version := game.ID(), game.Version()
			original.freezeGame(game)
			ageStoredGame(t, storage, gameID, stored)
			if !bytes.Contains(storage.states[gameID][version], []byte("Legacy Draw")) {
				t.Fatal("fixture did not age the timer's completion move")
			}

			manager := migratingTestManager(t, newMigratingTestDelegate(2), storage)
			if err := manager.Internals().RestoreTimers(); err != nil {
				t.Fatal(err)
			}
			state, err := manager.stateFromRecord(storage.states[gameID][version], version)
			if err != nil {
				t.Fatal(err)
			}
			gameState, _ := concreteStates(state)
			embedded := gameState.Timer.(*timer).Move
			if embedded == nil || embedded.Name != "Draw Card" || embedded.Revision != 2 {
				t.Fatalf("the embedded completion move loaded as %+v; want Draw Card at revision 2", embedded)
			}

			fired, err := manager.timers.ForceNextTimerWithError()
			if !fired || err != nil {
				t.Fatalf("the migrated timer did not fire: fired %v, err %v", fired, err)
			}
			loaded := manager.ModifiableGame(gameID)
			if loaded == nil || loaded.Version() != version+1 {
				t.Fatal("the timer's completion move did not advance the game")
			}
			completion, err := loaded.Move(version + 1)
			if err != nil || completion.Info().Name() != "Draw Card" {
				t.Fatalf("the completion move was %v, err %v; want Draw Card", completion, err)
			}
			if manager.timers.ForceNextTimer() {
				t.Fatal("timer completion was scheduled more than once")
			}
		})
	}
}

// (e) A failing step names itself, wraps the delegate's error, and loads
// nothing.
func TestFailingMigrationStepIsNamed(t *testing.T) {
	storage := newTestStorageManager()
	original, game := migratingTestGame(t, storage)
	gameID, version := game.ID(), game.Version()
	original.freezeGame(game)
	ageStoredGame(t, storage, gameID, 0)

	requireStep := func(t *testing.T, err error, kind StoredRecordKind, from int, wrapped error) *StoredRevisionError {
		t.Helper()
		revisionErr := requireStoredRevisionError(t, err, ErrStoredRevisionMigrationFailed, kind, 0, 2)
		if revisionErr.StepFrom != from || revisionErr.StepTo != from+1 {
			t.Errorf("error names step %d to %d; want %d to %d", revisionErr.StepFrom, revisionErr.StepTo, from, from+1)
		}
		if wrapped != nil && !stderrors.Is(err, wrapped) {
			t.Errorf("error %q does not wrap the delegate's error", err)
		}
		for _, want := range []string{
			revisionErr.GameType, string(kind), fmt.Sprintf("from revision %d to %d", from, from+1),
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not mention %q", err, want)
			}
		}
		return revisionErr
	}

	t.Run("state", func(t *testing.T) {
		delegate := newMigratingTestDelegate(2)
		delegate.failState = 1
		manager := migratingTestManager(t, delegate, storage)
		state, err := manager.stateFromRecord(storage.states[gameID][version], version)
		if state != nil {
			t.Error("a failed migration still returned a state")
		}
		revisionErr := requireStep(t, err, StoredRecordState, 1, errTestMigration)
		if revisionErr.Version != version {
			t.Errorf("error names version %d; want %d", revisionErr.Version, version)
		}
		stampStoredRevisionGameID(err, gameID)
		if !strings.Contains(err.Error(), gameID) {
			t.Errorf("error %q does not name the game", err)
		}
		if manager.ModifiableGame(gameID) != nil {
			if manager.ModifiableGame(gameID).CurrentState() != nil {
				t.Error("a game whose state could not be migrated still has a current state")
			}
		}
	})

	t.Run("state panic", func(t *testing.T) {
		delegate := newMigratingTestDelegate(2)
		delegate.panicState = 0
		manager := migratingTestManager(t, delegate, storage)
		_, err := manager.stateFromRecord(storage.states[gameID][version], version)
		requireStep(t, err, StoredRecordState, 0, nil)
		if !strings.Contains(err.Error(), "panicked") {
			t.Errorf("error %q does not say the migration panicked", err)
		}
	})

	t.Run("state shape", func(t *testing.T) {
		delegate := newMigratingTestDelegate(2)
		delegate.corruptState = func(raw *RawState) { raw.Players = raw.Players[:1] }
		manager := migratingTestManager(t, delegate, storage)
		_, err := manager.stateFromRecord(storage.states[gameID][version], version)
		requireStep(t, err, StoredRecordState, 0, nil)
		if !strings.Contains(err.Error(), "number of players") {
			t.Errorf("error %q does not say what the migration broke", err)
		}
	})

	t.Run("move", func(t *testing.T) {
		delegate := newMigratingTestDelegate(2)
		delegate.failMove = 1
		manager := migratingTestManager(t, delegate, storage)
		// States at versions without a timer still load; moves do not.
		loaded := manager.Game(gameID)
		if loaded == nil {
			t.Fatal("the game record did not load")
		}
		move, err := loaded.Move(1)
		if move != nil {
			t.Error("a failed migration still returned a move")
		}
		revisionErr := requireStep(t, err, StoredRecordMove, 1, errTestMigration)
		if revisionErr.GameID != gameID || revisionErr.Version != 1 {
			t.Errorf("error names game %q version %d; want %q version 1", revisionErr.GameID, revisionErr.Version, gameID)
		}
		if records := loaded.MoveRecords(0); records != nil {
			t.Error("uninflated move records were returned despite a failed migration")
		}
		// The timer's embedded move fails the state it is stored in.
		_, err = manager.stateFromRecord(storage.states[gameID][version], version)
		requireStep(t, err, StoredRecordTimerMove, 1, errTestMigration)
	})
}

// Renaming a property that holds an active timer is not supported, and fails
// the load rather than losing the timer. Removing one that is idle is fine.
func TestMigrationCannotLoseAnActiveTimer(t *testing.T) {
	storage := newTestStorageManager()
	original, game := migratingTestGame(t, storage)
	gameID, version := game.ID(), game.Version()
	original.freezeGame(game)
	ageStoredGame(t, storage, gameID, 0)

	delegate := newMigratingTestDelegate(2)
	manager := migratingTestManager(t, delegate, storage)
	renameTimerRef := func(record StateStorageRecord) StateStorageRecord {
		return editStoredState(t, record, func(envelope map[string]interface{}) {
			for _, raw := range envelope["Timers"].([]interface{}) {
				ref := raw.(map[string]interface{})["Ref"].(map[string]interface{})
				ref["PropName"] = "TimerBeforeItWasRenamed"
			}
		})
	}
	_, err := manager.stateFromRecord(renameTimerRef(storage.states[gameID][version]), version)
	if err == nil {
		t.Fatal("a stored active timer whose property is gone was silently dropped")
	}
	if !strings.Contains(err.Error(), "timer") {
		t.Errorf("error %q does not say a timer was the problem", err)
	}
	// Version 1 has the timer property but it was never started.
	if _, err := manager.stateFromRecord(renameTimerRef(storage.states[gameID][1]), 1); err != nil {
		t.Errorf("a stored idle timer whose property is gone failed the load: %v", err)
	}
}

// (f) Data newer than the binary is still refused, as is an invalid stamp.
func TestStoredRevisionNewerThanBinaryIsRefused(t *testing.T) {
	storage := newTestStorageManager()
	original, game := migratingTestGame(t, storage)
	gameID, version := game.ID(), game.Version()
	original.freezeGame(game)

	for _, test := range []struct {
		binary, stored int
		reason         error
	}{
		{2, 3, ErrStoredRevisionNewer},
		{1, 2, ErrStoredRevisionNewer},
		{0, 2, ErrStoredRevisionNewer},
		{2, -1, ErrStoredRevisionInvalid},
		{0, -1, ErrStoredRevisionInvalid},
	} {
		t.Run(fmt.Sprintf("binary %d stored %d", test.binary, test.stored), func(t *testing.T) {
			var delegate GameDelegate = durableTimerTestDelegate()
			if test.binary != 0 {
				delegate = newMigratingTestDelegate(test.binary)
			}
			manager := migratingTestManager(t, delegate, storage)
			record := stampedStoredState(t, storage.states[gameID][version], test.stored)
			state, err := manager.stateFromRecord(record, version)
			if state != nil {
				t.Error("a refused load still returned a state")
			}
			revisionErr := requireStoredRevisionError(t, err, test.reason, StoredRecordState, test.stored, test.binary)
			if revisionErr.GameType != manager.Delegate().Name() || revisionErr.Version != version {
				t.Errorf("error named %q version %d", revisionErr.GameType, revisionErr.Version)
			}

			loaded := manager.Game(gameID)
			stored := *storage.moves[gameID][1]
			stored.Revision = test.stored
			move, err := stored.inflateForState(loaded, nil)
			if move != nil {
				t.Error("a refused load still returned a move")
			}
			revisionErr = requireStoredRevisionError(t, err, test.reason, StoredRecordMove, test.stored, test.binary)
			if revisionErr.GameID != gameID || revisionErr.Version != 1 {
				t.Errorf("error named game %q version %d", revisionErr.GameID, revisionErr.Version)
			}
			if _, err := manager.Internals().InflateMoveStorageRecord(&stored, loaded); !stderrors.Is(err, test.reason) {
				t.Errorf("InflateMoveStorageRecord returned %v; want %v", err, test.reason)
			}
			if _, err := loaded.MoveJSONForPlayer(AdminPlayerIndex, &stored); !stderrors.Is(err, test.reason) {
				t.Errorf("MoveJSONForPlayer returned %v; want %v", err, test.reason)
			}
		})
	}

	// A game whose head is newer than the binary does not load at all.
	storage.states[gameID][version] = stampedStoredState(t, storage.states[gameID][version], 9)
	manager := migratingTestManager(t, newMigratingTestDelegate(2), storage)
	if state := manager.Game(gameID).State(version); state != nil {
		t.Error("a state newer than the binary was loaded")
	}
}

// A timer's embedded move inherits its envelope's revision; one that claims
// a different one is refused.
func TestTimerMoveInheritsEnvelopeRevision(t *testing.T) {
	storage := newTestStorageManager()
	original, game := migratingTestGame(t, storage)
	gameID, version := game.ID(), game.Version()
	original.freezeGame(game)
	manager := migratingTestManager(t, newMigratingTestDelegate(2), storage)
	stored := storage.states[gameID][version]

	if _, err := manager.stateFromRecord(stampTimerMoves(t, stored, 2), version); err != nil {
		t.Fatalf("embedded move agreeing with its envelope was refused: %v", err)
	}
	for _, embedded := range []int{1, 3, -1} {
		_, err := manager.stateFromRecord(stampTimerMoves(t, stored, embedded), version)
		requireStoredRevisionError(t, err, ErrStoredRevisionInvalid, StoredRecordTimerMove, embedded, 2)
	}
}

// (g) A game whose delegate declares no revision stores exactly what it did
// before revisions existed; one that does is stamped, on the storage path
// only.
func TestStoredRevisionStamping(t *testing.T) {
	t.Run("no declared revision", func(t *testing.T) {
		storage := newTestStorageManager()
		_, game := durableTimerTestGame(t, storage)
		for version, record := range storage.states[game.ID()] {
			if bytes.Contains(record, []byte("Revision")) {
				t.Errorf("stored state %d carries a revision: %s", version, record)
			}
		}
		for version, move := range storage.moves[game.ID()] {
			if move == nil {
				continue
			}
			blob, err := json.Marshal(move)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(blob, []byte("Revision")) {
				t.Errorf("stored move %d carries a revision: %s", version, blob)
			}
		}
		requireNoRevisionInViewerJSON(t, game)
	})

	t.Run("declared revision", func(t *testing.T) {
		storage := newTestStorageManager()
		_, game := migratingTestGame(t, storage)
		for version := 0; version <= game.Version(); version++ {
			var envelope struct {
				Revision int
				Timers   []struct{ Move map[string]json.RawMessage }
			}
			if err := json.Unmarshal(storage.states[game.ID()][version], &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.Revision != 2 {
				t.Errorf("stored state %d is stamped revision %d; want 2", version, envelope.Revision)
			}
			for _, timer := range envelope.Timers {
				if _, ok := timer.Move["Revision"]; ok {
					t.Errorf("stored state %d stamps a timer's embedded move, which inherits its envelope's revision", version)
				}
			}
			if move := storage.moves[game.ID()][version]; move != nil && move.Revision != 2 {
				t.Errorf("stored move %d is stamped revision %d; want 2", version, move.Revision)
			}
		}
		requireNoRevisionInViewerJSON(t, game)
	})
}

func requireNoRevisionInViewerJSON(t *testing.T, game *Game) {
	t.Helper()
	for _, player := range []PlayerIndex{0, ObserverPlayerIndex, AdminPlayerIndex} {
		for version := 0; version <= game.Version(); version++ {
			viewerJSON, err := game.JSONForPlayer(player, game.State(version))
			if err != nil {
				t.Fatal(err)
			}
			blob, err := json.Marshal(viewerJSON)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(blob, []byte("Revision")) {
				t.Errorf("viewer JSON for player %d at version %d carries a revision", player, version)
			}
		}
		for version := 1; version <= game.Version(); version++ {
			record, err := game.Manager().Storage().Move(game.ID(), version)
			if err != nil {
				t.Fatal(err)
			}
			moveJSON, err := game.MoveJSONForPlayer(player, record)
			if err != nil {
				t.Fatal(err)
			}
			blob, err := json.Marshal(moveJSON)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(blob, []byte("Revision")) {
				t.Errorf("move JSON for player %d at version %d carries a revision", player, version)
			}
		}
	}
}

// A migration is handed private copies: the stored record a storage layer
// or cache holds is never modified.
func TestMigrationDoesNotModifyStoredRecords(t *testing.T) {
	storage := newTestStorageManager()
	original, game := migratingTestGame(t, storage)
	gameID := game.ID()
	original.freezeGame(game)
	ageStoredGame(t, storage, gameID, 0)

	manager := migratingTestManager(t, newMigratingTestDelegate(2), storage)
	stored := storage.moves[gameID][1]
	before := *stored
	beforeBlob := string(stored.Blob)
	migrated, err := manager.migratedMoveRecord(StoredRecordMove, gameID, stored)
	if err != nil {
		t.Fatal(err)
	}
	if migrated == stored {
		t.Fatal("an older record was migrated in place")
	}
	if migrated.Name != "Test" || migrated.Revision != 2 || !strings.Contains(string(migrated.Blob), "ScoreIncrement") {
		t.Errorf("migrated record is %+v", migrated)
	}
	if stored.Name != before.Name || stored.Revision != before.Revision || string(stored.Blob) != beforeBlob {
		t.Errorf("migration modified the stored record: %+v", stored)
	}
	// A record already current is handed back as it is, with no copy.
	if again, err := manager.migratedMoveRecord(StoredRecordMove, gameID, migrated); err != nil || again != migrated {
		t.Errorf("a current record was not returned as is: %v", err)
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
