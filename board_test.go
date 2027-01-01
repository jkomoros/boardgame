package boardgame

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jkomoros/boardgame/enum"
	"github.com/workfit/tester/assert"
)

func TestBoard(t *testing.T) {
	game := testDefaultGame(t, false)

	gameState := game.CurrentState().ImmutableGameState().(*testGameState)

	board := gameState.MyBoard

	for i, space := range board.Spaces() {
		assert.For(t).ThatActual(space.Board()).Equals(board)
		assert.For(t).ThatActual(space.BoardIndex()).Equals(i)
		assert.For(t).ThatActual(space.Resizable()).IsFalse()
	}

}

func TestEnumBoardUsesValueOrderRatherThanNumericKey(t *testing.T) {
	set := enum.NewSet()
	boardEnum := set.MustAdd("sparse", map[enum.EnumKey]string{2: "Two", 10: "Ten"})
	deck := NewDeck()
	board := deck.NewBoardForEnum(boardEnum, 1)

	if board.SpaceAtKey(2) != board.SpaceAt(0) || board.SpaceAtKey(10) != board.SpaceAt(1) {
		t.Fatal("enum-keyed board did not use enum.Values order")
	}
	if board.SpaceAtKey(3) != nil {
		t.Fatal("enum-keyed board accepted an invalid key")
	}

	blob, err := json.Marshal(board)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(blob), `"Enum":"sparse"`) || !strings.Contains(string(blob), `"Keys":["Two","Ten"]`) {
		t.Fatalf("board JSON did not expose enum identity: %s", blob)
	}
}

func TestBoardRejectsWrongPersistedLengthAndBoundaryIndex(t *testing.T) {
	game := testDefaultGame(t, false)
	gameState, _ := concreteStates(game.CurrentState())
	board := gameState.MyBoard
	if board.SpaceAt(board.Len()) != nil || board.ImmutableSpaceAt(board.Len()) != nil {
		t.Fatal("board accepted index equal to Len")
	}

	blob, err := json.Marshal(board)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var raw boardJSONObj
	if err := json.Unmarshal(blob, &raw); err != nil {
		t.Fatalf("decode wrapper: %v", err)
	}
	raw.Spaces = append(raw.Spaces, raw.Spaces[0])
	corrupt, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal corrupt wrapper: %v", err)
	}
	if err := json.Unmarshal(corrupt, board); err == nil || !strings.Contains(err.Error(), "persisted spaces") {
		t.Fatalf("wrong-length board error = %v", err)
	}
}

func TestEnumBoardRejectsPersistedKeyRemapping(t *testing.T) {
	set := enum.NewSet()
	boardEnum := set.MustAdd("pile", map[enum.EnumKey]string{2: "Left", 10: "Right"})
	original := NewDeck().NewBoardForEnum(boardEnum, 1)
	blob, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	renamed := enum.NewSet().MustAdd("pile", map[enum.EnumKey]string{2: "Right", 10: "Left"})
	destination := NewDeck().NewBoardForEnum(renamed, 1)
	if err := json.Unmarshal(blob, destination); err == nil || !strings.Contains(err.Error(), "key order") {
		t.Fatalf("silently remapped stored piles: %v", err)
	}
	var legacy map[string]json.RawMessage
	if err := json.Unmarshal(blob, &legacy); err != nil {
		t.Fatal(err)
	}
	delete(legacy, "Enum")
	delete(legacy, "Keys")
	blob, err = json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(blob, destination); err != nil {
		t.Fatalf("rejected pre-enum legacy board: %v", err)
	}
}

// A counted transfer between boards of different shapes is refused before
// any space is looked at, and a space is named by its enum key, or by its
// index on a positional board. (internal/countsgame tests the transfer
// itself, on boards a real state owns.)
func TestMoveCountsToRefusesBoardsOfDifferentShapes(t *testing.T) {
	deck := NewDeck()
	sparse := enum.NewSet().MustAdd("sparse", map[enum.EnumKey]string{2: "Two", 10: "Ten"})
	other := enum.NewSet().MustAdd("other", map[enum.EnumKey]string{0: "A", 1: "B"})
	keyed := deck.NewBoardForEnum(sparse, 0)

	var spaceErr *BoardSpaceError
	for name, test := range map[string]struct {
		dest   ImmutableBoard
		counts []int
		want   string
	}{
		"another enum of the same size": {deck.NewBoardForEnum(other, 0), []int{0, 0}, "not keyed by the same enum"},
		"a positional board":            {deck.NewBoard(2, 0), []int{0, 0}, "not keyed by the same enum"},
		"a nil board":                   {nil, []int{0, 0}, "destination is not a board"},
		"itself":                        {keyed, []int{0, 0}, "the same board"},
		"too few counts":                {deck.NewBoardForEnum(sparse, 0), []int{0}, "counts has 1 entries but the boards have 2 spaces"},
	} {
		err := keyed.MayMoveCountsTo(test.dest, test.counts)
		if err == nil || !strings.Contains(err.Error(), test.want) || errors.As(err, &spaceErr) {
			t.Errorf("%s gave error %v; want %q, blaming no space", name, err, test.want)
		}
	}
	if err := deck.NewBoard(3, 0).MayMoveCountsTo(deck.NewBoard(2, 0), []int{0, 0, 0}); err == nil || !strings.Contains(err.Error(), "3 spaces but destination has 2") {
		t.Errorf("boards of different lengths gave error %v", err)
	}

	if got := keyed.(*board).spaceLabel(1); got != "Ten" {
		t.Errorf("an enum-keyed board calls its second space %q; want Ten", got)
	}
	if got := deck.NewBoard(3, 0).(*board).spaceLabel(2); got != "space 2" {
		t.Errorf("a positional board calls its third space %q; want space 2", got)
	}
}
