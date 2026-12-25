package moves

import (
	"strings"
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/moves/interfaces"
	"github.com/jkomoros/boardgame/storage/memory"
)

// seatlessDelegate is dropInDelegate -- whose player state embeds
// behaviors.Seat -- with every SeatPlayer move removed and nothing else
// changed. The moves are found by asking each one whether it IS a seating
// move (interfaces.SeatPlayerMover), not by display name, so a reworded name
// cannot quietly stop this fixture from removing anything.
type seatlessDelegate struct {
	dropInDelegate
}

func (g *seatlessDelegate) ConfigureMoves() []boardgame.MoveConfig {
	var result []boardgame.MoveConfig
	removed := 0
	for _, config := range g.dropInDelegate.ConfigureMoves() {
		if seater, ok := config.Constructor()().(interfaces.SeatPlayerMover); ok && seater.IsSeatPlayerMove() {
			removed++
			continue
		}
		result = append(result, config)
	}
	if removed == 0 {
		panic("seatlessDelegate removed no SeatPlayer move; the fixture no longer tests anything")
	}
	return result
}

// TestSeaterWithoutSeatPlayerRefusesToBoot is the direct test of the first
// rule in validateBehaviorPairings (behavior_pairings.go): a player state that
// is a Seater needs a move that seats players. Without one the server has no
// way to put a user in a seat and NumSeatedActivePlayers() is permanently 0.
//
// Until this test the rule's only assertion anywhere was its error text
// quoted as a string in boardgame-util/lib/stub/seating_test.go; the check
// itself could be deleted and every test still passed.
func TestSeaterWithoutSeatPlayerRefusesToBoot(t *testing.T) {

	// Sanity: the same game with its SeatPlayer moves boots.
	if _, err := boardgame.NewGameManager(&dropInDelegate{}, memory.NewStorageManager()); err != nil {
		t.Fatalf("dropInDelegate should boot, got: %v", err)
	}

	_, err := boardgame.NewGameManager(&seatlessDelegate{}, memory.NewStorageManager())

	if err == nil {
		t.Fatal("a game whose player state embeds behaviors.Seat but which " +
			"configures no SeatPlayer move booted without complaint: nobody " +
			"can ever be seated")
	}

	for _, required := range []string{"Seater", "IsSeatPlayerMove", "moves.SeatPlayer"} {
		if !strings.Contains(err.Error(), required) {
			t.Errorf("the boot error should contain %q so the author knows "+
				"what is missing, got: %v", required, err)
		}
	}
}
