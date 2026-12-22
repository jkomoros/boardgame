package boardgame

import (
	"encoding/json"
	"fmt"
	"testing"
)

// mergedSanitizationState returns a copy of the default test game's current
// state with the first DrawDeck card moved into OtherStack, one of the two
// parts of the visible MyMergedStack concatenation. The "test" deck has
// dynamic component values, so whether that card's values are revealed
// depends on how the merged view is treated during sanitization.
func mergedSanitizationState(t *testing.T) (*state, *testGameState) {
	t.Helper()
	game := testDefaultGame(t, true)
	st, err := game.CurrentState().(*state).copy(false)
	if err != nil {
		t.Fatalf("copy state: %v", err)
	}
	gs, _ := concreteStates(st)
	if err := gs.DrawDeck.ComponentAt(0).MoveToNextSlot(gs.OtherStack); err != nil {
		t.Fatalf("move card into OtherStack: %v", err)
	}
	return st, gs
}

func sanitizeWithoutPanic(st *state, player PlayerIndex) (blob []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	sanitized, err := st.SanitizedForPlayer(player)
	if err != nil {
		return nil, err
	}
	return json.Marshal(sanitized)
}

// TestSanitizeVisibleMergedStackOverHiddenPartsIsDeterministic covers a
// visible merged stack whose parts are not visible. Previously the dynamic
// values of the parts' components were revealed or not depending on Go map
// order, and for order/len/nonempty parts the merged view could yield a
// generic component that made sanitization panic with index -2.
func TestSanitizeVisibleMergedStackOverHiddenPartsIsDeterministic(t *testing.T) {
	for _, partPolicy := range []string{"hidden", "len", "order", "nonempty"} {
		t.Run(partPolicy, func(t *testing.T) {
			st, gs := mergedSanitizationState(t)
			card := gs.OtherStack.ImmutableComponentAt(0)
			if card == nil {
				t.Fatal("OtherStack slot 0 is empty")
			}
			(&sanitizationTestConfig{
				Game: map[string]string{
					"OtherStack": partPolicy,
				},
			}).Install(st.Manager())

			var first []byte
			// Map iteration order is randomized per range, so repeated runs
			// exercise both orders of MyMergedStack and its parts.
			for i := 0; i < 64; i++ {
				blob, err := sanitizeWithoutPanic(st, 0)
				if err != nil {
					t.Fatalf("run %d: sanitize: %v", i, err)
				}
				if first == nil {
					first = blob
					continue
				}
				if string(blob) != string(first) {
					t.Fatalf("run %d: sanitized output differs between runs", i)
				}
			}

			sanitized, err := st.SanitizedForPlayer(0)
			if err != nil {
				t.Fatalf("sanitize: %v", err)
			}
			values := sanitized.(*state).dynamicComponentValues["test"][card.DeckIndex()]
			if got := values.(*testingComponentDynamic).IntVar; got != 0 {
				t.Errorf("dynamic IntVar of a card in a %s part = %d; want hidden (0)", partPolicy, got)
			}
		})
	}
}

