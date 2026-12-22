package boardgame

import "testing"

// testMoveRecordsBoundVersion is a player move with a property that is set
// only by DefaultsForState and is not part of the stored move blob, so its
// value in MoveJSONForPlayer shows which state the record was inflated
// against.
type testMoveRecordsBoundVersion struct {
	baseMove
	BoundVersion int `json:"-" sanitize:"visible"`
}

var testMoveRecordsBoundVersionConfig = NewMoveConfig(
	"Record Bound Version",
	func() Move {
		return new(testMoveRecordsBoundVersion)
	},
	nil)

func (t *testMoveRecordsBoundVersion) Reader() PropertyReader { return getDefaultReader(t) }
func (t *testMoveRecordsBoundVersion) ReadSetter() PropertyReadSetter {
	return getDefaultReadSetter(t)
}
func (t *testMoveRecordsBoundVersion) ReadSetConfigurer() PropertyReadSetConfigurer {
	return getDefaultReadSetConfigurer(t)
}
func (t *testMoveRecordsBoundVersion) DefaultsForState(state ImmutableState) {
	t.BoundVersion = state.Version()
}
func (t *testMoveRecordsBoundVersion) Legal(state ImmutableState, proposer PlayerIndex) error {
	return nil
}
func (t *testMoveRecordsBoundVersion) Apply(state State) error {
	_, players := concreteStates(state)
	players[0].Score++
	return nil
}

// TestMoveJSONForPlayerInflatesAgainstPreMoveState covers MoveJSONForPlayer
// restoring a historical move with defaults from the head state while taking
// its sanitization groups from the pre-move state. Both now come from the
// state the move was applied to.
func TestMoveJSONForPlayerInflatesAgainstPreMoveState(t *testing.T) {
	delegate := defaultTestGameDelegate(0)
	installer := delegate.moveInstaller
	delegate.moveInstaller = func(manager *GameManager) []MoveConfig {
		return append(installer(manager), testMoveRecordsBoundVersionConfig)
	}
	manager, err := NewGameManager(delegate, newTestStorageManager())
	if err != nil {
		t.Fatal(err)
	}
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatal(err)
	}

	propose := func() int {
		t.Helper()
		move := game.MoveByName("Record Bound Version")
		if err := <-game.ProposeMove(move, AdminPlayerIndex); err != nil {
			t.Fatalf("propose: %v", err)
		}
		return game.Version()
	}
	firstVersion := propose()
	propose()
	if game.Version() <= firstVersion {
		t.Fatal("second move did not advance the game")
	}

	record, err := manager.Storage().Move(game.ID(), firstVersion)
	if err != nil {
		t.Fatal(err)
	}
	if record.Name != "Record Bound Version" {
		t.Fatalf("record at version %d is %q", firstVersion, record.Name)
	}
	projected, err := game.MoveJSONForPlayer(ObserverPlayerIndex, record)
	if err != nil {
		t.Fatal(err)
	}
	properties, _ := projected.(map[string]interface{})["Properties"].(PropertyCollection)
	if got, want := properties["BoundVersion"], firstVersion-1; got != want {
		t.Fatalf("BoundVersion = %v; want %d (the pre-move state), head is %d", got, want, game.Version())
	}
}
