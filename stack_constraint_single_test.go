package boardgame

import (
	"encoding/json"
	"testing"

	"github.com/jkomoros/boardgame/errors"
)

// TestSingleComponentBulkMoveRejectionLeavesLiveStateUnchanged pins the path
// the other atomicity tests don't reach. A bulk move of two or more components
// into a constrained stack is validated on a copy of the state, but a bulk
// move of exactly one is validated against the live state (there is no
// earlier component whose arrival a later check would need to see). A
// rejection there must still leave the live state exactly as it was.
func TestSingleComponentBulkMoveRejectionLeavesLiveStateUnchanged(t *testing.T) {
	operations := []struct {
		name string
		move func(source, destination Stack) error
	}{
		{"MoveAllTo", func(source, destination Stack) error { return source.MoveAllTo(destination) }},
		{"MoveCountTo", func(source, destination Stack) error { return source.MoveCountTo(destination, 1) }},
	}

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			game := testGameWithMutableConstraints(t)
			gameState, playerStates := concreteStates(game.CurrentState())

			source := gameState.OtherStack
			destination := playerStates[0].Hand
			if err := gameState.DrawDeck.First().MoveTo(source, 0); err != nil {
				t.Fatalf("populate source: %v", err)
			}
			if source.NumComponents() != 1 {
				t.Fatalf("source holds %d components; this test needs exactly one", source.NumComponents())
			}

			moved := source.ImmutableComponents()
			locate := func(when string) {
				t.Helper()
				for slot, component := range moved {
					if component == nil {
						continue
					}
					stack, gotSlot, err := component.ContainingImmutableStack()
					if err != nil {
						t.Fatalf("locate component from source slot %d %s: %v", slot, when, err)
					}
					if stack != source || gotSlot != slot {
						t.Fatalf("component from source slot %d is at %v slot %d %s", slot, stack, gotSlot, when)
					}
				}
			}
			locate("before the move")

			calls := 0
			sawLiveState := false
			mustAddStackConstraint(t, destination, func(dest ImmutableStack, proposed []ImmutableComponentInstance, st ImmutableState) error {
				calls++
				suppliedGameState, _ := concreteStates(st)
				sawLiveState = suppliedGameState == gameState
				return errors.New("nothing accepted")
			})

			before, err := json.Marshal(game.CurrentState())
			if err != nil {
				t.Fatalf("marshal state before %s: %v", operation.name, err)
			}

			err = operation.move(source, destination)
			if err == nil || err.Error() != "nothing accepted" {
				t.Fatalf("%s error = %v, want the constraint's rejection", operation.name, err)
			}
			if calls != 1 {
				t.Fatalf("constraint evaluated %d times, want once", calls)
			}
			//This is what makes the single-component path different, and why
			//the StackConstraint contract matters most there: the state the
			//constraint was handed is the live one, not a disposable copy.
			if !sawLiveState {
				t.Fatalf("%s of one component validated on a copied state; this test is meant to cover live validation", operation.name)
			}

			after, err := json.Marshal(game.CurrentState())
			if err != nil {
				t.Fatalf("marshal state after %s: %v", operation.name, err)
			}
			if string(after) != string(before) {
				t.Fatalf("state changed after rejected %s\nbefore: %s\n after: %s", operation.name, before, after)
			}
			locate("after the rejection")
			if destination.NumComponents() != 0 {
				t.Fatalf("destination holds %d components after rejection, want 0", destination.NumComponents())
			}
		})
	}
}
