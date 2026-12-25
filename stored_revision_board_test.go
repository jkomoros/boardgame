package boardgame

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/jkomoros/boardgame/enum"
)

// boardSpaceIndexes is the deck indexes each space of a board holds, in order.
func boardSpaceIndexes(t *testing.T, board ImmutableBoard) [][]int {
	t.Helper()
	result := make([][]int, board.Len())
	for i, space := range board.ImmutableSpaces() {
		result[i] = []int{}
		for _, component := range space.ImmutableComponents() {
			result[i] = append(result[i], component.DeckIndex())
		}
	}
	return result
}

// A board assembled from the stored values of separate stacks decodes into a
// real Board holding the same components in the same order as one built the
// ordinary way.
func TestRawBoardFromStacksMatchesARealBoard(t *testing.T) {
	game := testDefaultGame(t, false)
	source, err := game.CurrentState().(*state).copy(false)
	if err != nil {
		t.Fatal(err)
	}
	gameState, _ := concreteStates(source)
	board := gameState.MyBoard
	// Give the spaces different contents, in an order worth preserving.
	for _, target := range []int{0, 0, 2} {
		if err := gameState.DrawDeck.First().MoveToLastSlot(board.SpaceAt(target)); err != nil {
			t.Fatal(err)
		}
	}
	want := boardSpaceIndexes(t, board)
	if len(want[0]) < 2 || len(want[0]) == len(want[1]) || len(want[2]) == 0 {
		t.Fatalf("fixture board holds %v", want)
	}

	// The stored value of each space is what a separate Stack property of
	// the same contents stores.
	stacks := make([]json.RawMessage, board.Len())
	for i, space := range board.Spaces() {
		if stacks[i], err = json.Marshal(space); err != nil {
			t.Fatal(err)
		}
	}
	assembled, err := RawBoardFromStacks(stacks...)
	if err != nil {
		t.Fatal(err)
	}
	normal, err := json.Marshal(board)
	if err != nil {
		t.Fatal(err)
	}
	if string(assembled) != string(normal) {
		t.Errorf("assembled board is\n%s\nwant what the board itself stores\n%s", assembled, normal)
	}

	// It decodes into a real board of a fresh state.
	fresh, err := game.manager.emptyState(len(source.playerStates))
	if err != nil {
		t.Fatal(err)
	}
	freshGame, _ := concreteStates(fresh)
	if err := json.Unmarshal(assembled, freshGame.MyBoard); err != nil {
		t.Fatal(err)
	}
	if got := boardSpaceIndexes(t, freshGame.MyBoard); !reflect.DeepEqual(got, want) {
		t.Errorf("decoded board holds %v; want %v", got, want)
	}

	// A migration that replaces the board's stored value with the assembled
	// one loads the whole state.
	record := editStoredState(t, source.StorageRecord(), func(envelope map[string]interface{}) {
		var value interface{}
		if err := json.Unmarshal(assembled, &value); err != nil {
			t.Fatal(err)
		}
		envelope["Game"].(map[string]interface{})["MyBoard"] = value
	})
	loaded, err := game.manager.stateFromRecord(record, source.Version())
	if err != nil {
		t.Fatal(err)
	}
	loadedGame, _ := concreteStates(loaded)
	if got := boardSpaceIndexes(t, loadedGame.MyBoard); !reflect.DeepEqual(got, want) {
		t.Errorf("loaded board holds %v; want %v", got, want)
	}
}

// Stacks with a maximum size, gathered into a board keyed by an enum: the
// spaces are taken in the order of the enum's values, and the keys are
// recorded when the board is next stored.
func TestRawBoardFromStacksWithMaxSizeIntoEnumBoard(t *testing.T) {
	stacks := []json.RawMessage{
		json.RawMessage(`{"Deck":"cards","Indexes":[4,2],"IDs":[],"IDsLastSeen":{},"ShuffleCount":0,"MaxSize":12}`),
		json.RawMessage(`{"Deck":"cards","Indexes":[],"IDs":[],"IDsLastSeen":{},"ShuffleCount":3,"MaxSize":12}`),
	}
	assembled, err := RawBoardFromStacks(stacks...)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(assembled), "Keys") || strings.Contains(string(assembled), "Enum") {
		t.Errorf("assembled board claims enum keys: %s", assembled)
	}

	boardEnum := enum.NewSet().MustAdd("pile", map[enum.EnumKey]string{2: "Left", 10: "Right"})
	destination := NewDeck().NewBoardForEnum(boardEnum, 12).(*board)
	if err := json.Unmarshal(assembled, destination); err != nil {
		t.Fatal(err)
	}
	left, right := destination.SpaceAtKey(2).(*growableStack), destination.SpaceAtKey(10).(*growableStack)
	if !reflect.DeepEqual(left.indexes, []int{4, 2}) || len(right.indexes) != 0 {
		t.Errorf("spaces hold %v and %v; want [4 2] and none", left.indexes, right.indexes)
	}
	if left.maxSize != 12 || right.maxSize != 12 || right.shuffleCount != 3 || left.deckName != "cards" {
		t.Errorf("space metadata did not survive: %+v, %+v", left, right)
	}

	// A board with the wrong number of spaces refuses it.
	tooSmall := NewDeck().NewBoard(1, 12)
	if err := json.Unmarshal(assembled, tooSmall); err == nil {
		t.Error("a board with fewer spaces accepted the assembled value")
	}

	// The helper does not alias its arguments.
	stacks[0][2] = 'X'
	if strings.Contains(string(assembled), "X") {
		t.Error("the assembled board aliases the stack values it was given")
	}
}

func TestRawBoardFromStacksRefusesWhatIsNotAGrowableStack(t *testing.T) {
	growable := json.RawMessage(`{"Deck":"cards","Indexes":[1],"IDs":[],"IDsLastSeen":{},"ShuffleCount":0}`)
	for _, test := range []struct {
		description string
		stacks      []json.RawMessage
		want        string
	}{
		{"no stacks", nil, "at least one"},
		{"a missing property", []json.RawMessage{growable, nil}, "no stored value"},
		{"invalid JSON", []json.RawMessage{growable, json.RawMessage(`{`)}, "not the stored value of a stack"},
		{"a number", []json.RawMessage{json.RawMessage(`3`)}, "not the stored value of a stack"},
		{"null", []json.RawMessage{json.RawMessage(`null`)}, "not the stored value of a stack"},
		{"another kind of object", []json.RawMessage{json.RawMessage(`{"Spaces":[]}`)}, "not the stored value of a stack"},
		{"no deck", []json.RawMessage{json.RawMessage(`{"Indexes":[]}`)}, "names no deck"},
		{
			"a sized stack",
			[]json.RawMessage{json.RawMessage(`{"Deck":"cards","Indexes":[1,-1],"IDs":[],"IDsLastSeen":{},"ShuffleCount":0,"Size":2}`)},
			"SizedStack",
		},
		{
			"mixed decks",
			[]json.RawMessage{growable, json.RawMessage(`{"Deck":"tokens","Indexes":[],"IDs":[],"IDsLastSeen":{},"ShuffleCount":0}`)},
			"deck",
		},
	} {
		t.Run(test.description, func(t *testing.T) {
			board, err := RawBoardFromStacks(test.stacks...)
			if err == nil {
				t.Fatalf("got %s; want an error", board)
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %q does not mention %q", err, test.want)
			}
		})
	}
}
