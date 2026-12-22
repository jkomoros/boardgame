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
