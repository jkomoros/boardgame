package boardgame

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestEmptyConcatenationMarshalsEmptyIDs covers a concatenated stack whose
// parts have no slots, which used to marshal "IDs": null where every other
// stack marshals [].
func TestEmptyConcatenationMarshalsEmptyIDs(t *testing.T) {
	game := testDefaultGame(t, false)
	deck := game.Manager().Chest().Deck("test")
	merged := NewConcatenatedStack(deck.NewStack(0), deck.NewStack(0))

	blob, err := json.Marshal(merged)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(blob), `"IDs":[]`) {
		t.Fatalf("empty concatenation marshalled %s; want \"IDs\":[]", blob)
	}
}

// TestSortingEmptyStackKeepsEmptyIndexes covers SortComponents on an empty
// stack, which used to leave its indexes nil so the stored state carried
// "Indexes": null until a component was inserted.
func TestSortingEmptyStackKeepsEmptyIndexes(t *testing.T) {
	game := testDefaultGame(t, false)
	st, err := game.CurrentState().(*state).copy(false)
	if err != nil {
		t.Fatalf("copy state: %v", err)
	}
	g, _ := concreteStates(st)
	empty := g.MyBoard.SpaceAt(0)
	if empty.Len() != 0 {
		t.Fatalf("board space 0 has %d slots; want an empty stack", empty.Len())
	}
	less := func(i, j ImmutableComponentInstance) bool { return false }
	if err := empty.SortComponents(less); err != nil {
		t.Fatalf("SortComponents: %v", err)
	}

	blob, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(blob), `"Indexes":[]`) {
		t.Fatalf("sorted empty stack marshalled %s; want \"Indexes\":[]", blob)
	}
}

// TestConcatenationWithUnboundedPartIsUnbounded covers MaxSize on a
// concatenated stack. A part's MaxSize of 0 means "no limit", so summing the
// parts used to report the bounded parts' total as the whole's limit:
// unbounded + 1 came out as 1, and was serialized as "MaxSize": 1.
func TestConcatenationWithUnboundedPartIsUnbounded(t *testing.T) {
	game := testDefaultGame(t, false)
	deck := game.Manager().Chest().Deck("test")

	tests := []struct {
		name   string
		merged ImmutableStack
		want   int
	}{
		{"unbounded then bounded", NewConcatenatedStack(deck.NewStack(0), deck.NewStack(1)), 0},
		{"bounded then unbounded", NewConcatenatedStack(deck.NewStack(1), deck.NewStack(0)), 0},
		{"all unbounded", NewConcatenatedStack(deck.NewStack(0), deck.NewStack(0)), 0},
		{"all bounded", NewConcatenatedStack(deck.NewStack(2), deck.NewStack(3)), 5},
		{"sized and bounded", NewConcatenatedStack(deck.NewSizedStack(2), deck.NewStack(3)), 5},
		{"sized and unbounded", NewConcatenatedStack(deck.NewSizedStack(2), deck.NewStack(0)), 0},
		//A sized stack with no slots has MaxSize 0 but is full, not unbounded.
		{"empty sized and bounded", NewConcatenatedStack(deck.NewSizedStack(0), deck.NewStack(3)), 3},
		{
			"nested unbounded",
			NewConcatenatedStack(NewConcatenatedStack(deck.NewStack(0), deck.NewStack(1)), deck.NewStack(4)),
			0,
		},
		{"overlapped", NewOverlappedStack(deck.NewSizedStack(2), deck.NewSizedStack(2)), 2},
	}
	for _, tt := range tests {
		if got := tt.merged.MaxSize(); got != tt.want {
			t.Errorf("%s: MaxSize() = %d; want %d", tt.name, got, tt.want)
		}
	}

	blob, err := json.Marshal(NewConcatenatedStack(deck.NewStack(0), deck.NewStack(1)))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(blob), `"MaxSize"`) {
		t.Fatalf("unbounded concatenation marshalled %s; want no MaxSize", blob)
	}
}
