package boardgame

import (
	"encoding/json"
	"testing"
)

// TestContractSizeKeepsComponentIndexCurrent covers ContractSize removing an
// empty slot to the left of a component. The state's component index used to
// keep the component's old slot, so the shifted component could not be moved
// again in the same state.
func TestContractSizeKeepsComponentIndexCurrent(t *testing.T) {
	game := testDefaultGame(t, false)
	st, err := game.CurrentState().(*state).copy(false)
	if err != nil {
		t.Fatalf("copy state: %v", err)
	}
	g, ps := concreteStates(st)
	testDeck := game.Manager().Chest().Deck("test")

	if err := testDeck.ComponentAt(0).Instance(st).MoveTo(g.DownSizeStack, 0); err != nil {
		t.Fatalf("move component 0: %v", err)
	}
	if err := testDeck.ComponentAt(1).Instance(st).MoveTo(g.DownSizeStack, 2); err != nil {
		t.Fatalf("move component 1: %v", err)
	}

	// Removes the empty slots 3 and 1, shifting component 1 from slot 2 to 1.
	if err := g.DownSizeStack.ContractSize(2); err != nil {
		t.Fatalf("ContractSize: %v", err)
	}
	shifted := g.DownSizeStack.ComponentAt(1)
	if shifted == nil || !shifted.Equivalent(testDeck.ComponentAt(1)) {
		t.Fatalf("slot 1 after contracting = %v; want component 1", shifted)
	}

	if err := shifted.MoveToNextSlot(ps[0].Hand); err != nil {
		t.Fatalf("moving the shifted component in the same state: %v", err)
	}
}

// TestResizedOverlapPartSerializes covers ExpandSize on one part of an
// overlapped merged stack. The overlap view used to index every part by the
// first part's length, so marshalling the state panicked instead of letting
// validation report the mismatched parts.
func TestResizedOverlapPartSerializes(t *testing.T) {
	game := testDefaultGame(t, false)
	st, err := game.CurrentState().(*state).copy(false)
	if err != nil {
		t.Fatalf("copy state: %v", err)
	}
	g, _ := concreteStates(st)

	first := g.DownSizeStack
	second := g.OtherStack
	if err := second.SetSize(first.Len()); err != nil {
		t.Fatalf("SetSize: %v", err)
	}
	overlap := NewOverlappedStack(first, second).(*mergedStack)
	if err := overlap.Valid(); err != nil {
		t.Fatalf("overlap invalid before resize: %v", err)
	}

	for _, part := range []SizedStack{first, second} {
		if err := part.ExpandSize(2); err != nil {
			t.Fatalf("ExpandSize: %v", err)
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("marshal overlap after resizing one part panicked: %v", r)
				}
			}()
			if _, err := json.Marshal(overlap); err != nil {
				t.Fatalf("marshal: %v", err)
			}
			_ = overlap.IDs()
			_ = overlap.NumComponents()
			_ = overlap.ImmutableComponents()
		}()
		if part == first {
			if err := overlap.Valid(); err == nil {
				t.Error("overlap with mismatched part lengths reported valid")
			}
		}
	}
}
