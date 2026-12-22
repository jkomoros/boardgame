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
