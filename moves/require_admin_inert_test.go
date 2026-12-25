package moves

import (
	"strings"
	"testing"
)

// TestRequireAdminIsRefusedWhereNothingEnforcesIt pins that WithRequireAdmin
// is accepted only by a move whose Legal actually consults it.
//
// SelectTeam, SelectRole and SelectColor were registered as consumers of the
// option, but none of them ever called checkRequireAdmin: the option was
// accepted at boot and then ignored, so a selection its author marked
// admin-only was open to every seated player. An option with no effect is
// already a configuration error for every other option (see
// validateCustomConfiguration); this one had simply been waved through.
func TestRequireAdminIsRefusedWhereNothingEnforcesIt(t *testing.T) {
	manager, _ := newGatheringGameManager(t)
	auto := NewAutoConfigurer(manager.Delegate())

	for description, move := range map[string]AutoConfigurableMove{
		"SelectTeam":  new(SelectTeam),
		"SelectRole":  new(SelectRole),
		"SelectColor": new(SelectColor),
	} {
		_, err := auto.Config(move, WithRequireAdmin())
		if err == nil {
			t.Errorf("%s accepted WithRequireAdmin, but its Legal never checks it", description)
			continue
		}
		if !strings.Contains(err.Error(), "WithRequireAdmin") {
			t.Errorf("%s: the error should name the ignored option, got: %v", description, err)
		}
	}

	if _, err := auto.Config(new(CloseAllSeats), WithRequireAdmin()); err != nil {
		t.Errorf("CloseAllSeats enforces WithRequireAdmin and should accept it, got: %v", err)
	}
}
