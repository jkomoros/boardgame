package api

import (
	"reflect"
	"testing"

	"github.com/jkomoros/boardgame"
)

// formFieldDefault returns the served default of one field of form.
func formFieldDefault(t *testing.T, form *moveForm, name string) interface{} {
	t.Helper()
	for _, field := range form.Fields {
		if field.Name == name {
			return field.DefaultValue
		}
	}
	t.Fatalf("form %q has no field %q", form.Name, name)
	return nil
}

// TestAnyPlayerFormIsTheViewersProposal pins the server half of AnyPlayer's
// propose-time target defaulting (GO-BUGS S2): a viewer's form is the move
// as that viewer would propose it, TargetPlayerIndex filled in from the
// viewer, and its LegalForPlayer/LegalForAnyone judge that one move. They used
// to depend on AnyPlayer.Legal(viewer) writing the target before the admin
// call ran on the same instance.
func TestAnyPlayerFormIsTheViewersProposal(t *testing.T) {
	game, state := werewolfProjectionFixture(t, "Day", 0)
	s := &Server{}
	const name = "Cast Vote"

	legalForSomeone := false
	for viewer := boardgame.PlayerIndex(0); int(viewer) < len(state.PlayerStates()); viewer++ {
		move := game.MoveByNameForState(name, state)
		if move == nil {
			t.Fatalf("no %q move", name)
		}
		form := s.legalMoveForm(game, state, move, viewer)
		if got := formFieldDefault(t, form, "TargetPlayerIndex"); got != viewer {
			t.Errorf("viewer %v: served TargetPlayerIndex = %v, want the viewer", viewer, got)
		}
		if form.LegalForPlayer && !form.LegalForAnyone {
			t.Errorf("viewer %v: legal for the viewer but not for anyone", viewer)
		}
		legalForSomeone = legalForSomeone || form.LegalForPlayer

		// AnyPlayer's own checks are catalog atoms now, and a client can
		// evaluate them: they read only the viewer's own move field and the
		// target's public SeatFilled flag.
		atoms := map[string]bool{}
		for _, entry := range form.Preconditions {
			if entry.Name == "proposerIsPlayerFromMove" || entry.Name == "playerBoolAt" {
				atoms[entry.Name] = true
				if !entry.Evaluable {
					t.Errorf("viewer %v: AnyPlayer atom %q is not client-evaluable: %+v", viewer, entry.Name, entry)
				}
			}
		}
		if !atoms["proposerIsPlayerFromMove"] || !atoms["playerBoolAt"] {
			t.Errorf("viewer %v: ledger lacks AnyPlayer's atoms: %+v", viewer, form.Preconditions)
		}

		// The admin verdict is the viewer-defaulted move's, however the
		// calls are ordered.
		defaulted := game.MoveByNameForState(name, state)
		boardgame.ApplyProposerDefaults(defaulted, state, viewer)
		if want := defaulted.Legal(state, boardgame.AdminPlayerIndex) == nil; form.LegalForAnyone != want {
			t.Errorf("viewer %v: LegalForAnyone = %v, want %v (admin on the viewer's proposal)", viewer, form.LegalForAnyone, want)
		}

		// Serving the same form again (on the already-defaulted instance or a
		// fresh one) gives the same answer.
		again := s.legalMoveForm(game, state, move, viewer)
		fresh := s.legalMoveForm(game, state, game.MoveByNameForState(name, state), viewer)
		for label, other := range map[string]*moveForm{"again": again, "fresh": fresh} {
			if other.LegalForPlayer != form.LegalForPlayer || other.LegalForPlayerError != form.LegalForPlayerError || other.LegalForAnyone != form.LegalForAnyone || !reflect.DeepEqual(other.Preconditions, form.Preconditions) {
				t.Errorf("viewer %v: %s form differs: %+v vs %+v", viewer, label, other, form)
			}
		}
	}
	if !legalForSomeone {
		t.Fatal("the fixture should let at least one viewer vote, or the fence is vacuous")
	}

	// An observer proposes nothing, so its form keeps the unset target, and
	// an unset target is legal for nobody.
	observer := s.legalMoveForm(game, state, game.MoveByNameForState(name, state), boardgame.ObserverPlayerIndex)
	if got := formFieldDefault(t, observer, "TargetPlayerIndex"); got != boardgame.ObserverPlayerIndex {
		t.Errorf("observer: served TargetPlayerIndex = %v, want the unset sentinel", got)
	}
	if observer.LegalForPlayer || observer.LegalForAnyone {
		t.Errorf("observer: an unset target was judged legal: %+v", observer)
	}
}
