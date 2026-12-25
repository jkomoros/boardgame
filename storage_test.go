package boardgame

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
)

//This file is actually used to just implement a shim StorageManager so our
//own package tests can run. The shim is basically storage/memory/StorageManager.

type testStorageManager struct {
	// mu guards the maps and the records in them: games are read from other
	// goroutines while a game's main loop saves.
	mu sync.RWMutex
	// afterStateRead, if set, is called at the end of every successful State
	// read, outside mu, on the reading goroutine. Tests use it to hold a reader
	// between loading a state and whatever it does with it.
	afterStateRead func(gameID string, version int)

	states map[string]map[int]StateStorageRecord
	moves  map[string]map[int]*MoveStorageRecord
	games  map[string]*GameStorageRecord
}

func newTestStorageManager() *testStorageManager {
	//InMemoryStorageManager is an extremely simple StorageManager that just keeps
	//track of the objects in memory.
	return &testStorageManager{
		states: make(map[string]map[int]StateStorageRecord),
		moves:  make(map[string]map[int]*MoveStorageRecord),
		games:  make(map[string]*GameStorageRecord),
	}
}

func (t *testStorageManager) String() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	var results []string

	results = append(results, "States")

	for key, states := range t.states {
		results = append(results, key)
		for version, state := range states {
			results = append(results, strconv.Itoa(version)+": "+string(state))
		}
	}

	results = append(results, "Games")

	for key, game := range t.games {
		results = append(results, key, game.Name, game.ID, strconv.Itoa(game.Version))
	}

	return strings.Join(results, "\n")
}

func (t *testStorageManager) State(gameID string, version int) (StateStorageRecord, error) {
	record, err := t.state(gameID, version)
	if err != nil {
		return nil, err
	}
	t.mu.RLock()
	hook := t.afterStateRead
	t.mu.RUnlock()
	if hook != nil {
		hook(gameID, version)
	}
	return record, nil
}

func (t *testStorageManager) state(gameID string, version int) (StateStorageRecord, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.stateLocked(gameID, version)
}

func (t *testStorageManager) stateLocked(gameID string, version int) (StateStorageRecord, error) {
	if gameID == "" {
		return nil, errors.New("No game provided")
	}

	if version < 0 {
		return nil, errors.New("Illegal version")
	}

	versionMap, ok := t.states[gameID]

	if !ok {
		return nil, errors.New("That game does not exist")
	}

	record, ok := versionMap[version]

	if !ok {
		return nil, errors.New("That version of that game doesn't exist")
	}

	return record, nil
}

func (t *testStorageManager) Moves(gameID string, fromVersion, toVersion int) ([]*MoveStorageRecord, error) {
	//fromVersion is exclusive, unless it is toVersion.
	if fromVersion == toVersion {
		fromVersion--
	}
	result := make([]*MoveStorageRecord, toVersion-fromVersion)

	index := 0
	for i := fromVersion + 1; i <= toVersion; i++ {
		move, err := t.Move(gameID, i)
		if err != nil {
			return nil, err
		}
		result[index] = move
		index++
	}
	return result, nil
}

func (t *testStorageManager) Move(gameID string, version int) (*MoveStorageRecord, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if gameID == "" {
		return nil, errors.New("No game provided")
	}

	if version < 0 {
		return nil, errors.New("Illegal version")
	}

	versionMap, ok := t.moves[gameID]

	if !ok {
		return nil, errors.New("That game does not exist")
	}

	record, ok := versionMap[version]

	if !ok {
		return nil, errors.New("That version of that game doesn't exist")
	}

	return record, nil
}

func (t *testStorageManager) Game(id string) (*GameStorageRecord, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	record := t.games[id]

	if record == nil {
		return nil, errors.New("That game does not exist")
	}

	//Callers keep what they are given, and SaveProposalFrontier updates the
	//stored record, so hand out a copy.
	result := *record

	return &result, nil

}

func (t *testStorageManager) SaveGameAndCurrentState(game *GameStorageRecord, state StateStorageRecord, move *MoveStorageRecord) error {
	if game == nil {
		return errors.New("No game provided")
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	//TODO: validate that state.Version is reasonable.

	if _, ok := t.states[game.ID]; !ok {
		t.states[game.ID] = make(map[int]StateStorageRecord)
	}

	if _, ok := t.moves[game.ID]; !ok {
		t.moves[game.ID] = make(map[int]*MoveStorageRecord)
	}

	version := game.Version

	versionMap := t.states[game.ID]
	moveMap := t.moves[game.ID]

	if _, ok := versionMap[version]; ok {
		//Wait, there was already a version stored there?
		return errors.New("There was already a version for that game stored")
	}

	if _, ok := moveMap[version]; ok {
		//Wait, there was already a version stored there?
		return errors.New("There was already a version for that game stored")
	}

	versionMap[version] = state
	moveMap[version] = move

	stored := *game
	t.games[game.ID] = &stored

	return nil
}

func (t *testStorageManager) SaveProposalFrontier(gameID string, stateVersion, frontierVersion int) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	game := t.games[gameID]
	if game == nil || game.Version != stateVersion {
		return errors.New("proposal frontier used a stale or missing game version")
	}
	game.ProposalFrontierKnown = frontierVersion >= 0
	game.ProposalFrontierVersion = frontierVersion
	return nil
}

func (t *testStorageManager) TimerWakeups(gameName string) ([]TimerWakeup, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	var result []TimerWakeup
	for _, game := range t.games {
		if game == nil || game.Name != gameName || game.Finished {
			continue
		}
		state, err := t.stateLocked(game.ID, game.Version)
		if err != nil {
			return nil, err
		}
		wakeups, err := TimerWakeupsFromStateStorage(game.ID, state)
		if err != nil {
			return nil, err
		}
		result = append(result, wakeups...)
	}
	return result, nil
}

type conditionalFrontierStorage struct {
	StorageManager
	available bool
}

func (*conditionalFrontierStorage) SaveProposalFrontier(string, int, int) error { return nil }
func (c *conditionalFrontierStorage) ProposalFrontierStorageAvailable() bool    { return c.available }

type availabilityOnlyStorage struct{ StorageManager }

func (*availabilityOnlyStorage) ProposalFrontierStorageAvailable() bool { return true }

func TestSupportsProposalFrontierStorageHonorsWrappers(t *testing.T) {
	if !SupportsProposalFrontierStorage(newTestStorageManager()) {
		t.Fatal("direct frontier storage was not detected")
	}
	if SupportsProposalFrontierStorage(&conditionalFrontierStorage{}) {
		t.Fatal("wrapper falsely advertised unavailable frontier storage")
	}
	if SupportsProposalFrontierStorage(&availabilityOnlyStorage{}) {
		t.Fatal("availability marker without frontier storage was accepted")
	}
	if !SupportsProposalFrontierStorage(&conditionalFrontierStorage{available: true}) {
		t.Fatal("wrapper hid available frontier storage")
	}
}

func TestSupportsTimerWakeupStorage(t *testing.T) {
	if !SupportsTimerWakeupStorage(newTestStorageManager()) {
		t.Fatal("direct timer wakeup storage was not detected")
	}
	if SupportsTimerWakeupStorage(&availabilityOnlyStorage{}) {
		t.Fatal("availability marker without timer wakeup storage was accepted")
	}
}

func (t *testStorageManager) PlayerMoveApplied(game *GameStorageRecord) error {
	//Pass
	return nil
}

func (t *testStorageManager) FetchInjectedDataForGame(gameID string, dataType string) interface{} {
	return nil
}

func (t *testStorageManager) AgentState(gameID string, player PlayerIndex) ([]byte, error) {
	//TODO: implement
	return nil, nil
}

func (t *testStorageManager) SaveAgentState(gameID string, player PlayerIndex, state []byte) error {
	//TODO: implement
	return nil
}
