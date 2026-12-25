package moves

import (
	"strings"
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/storage/memory"
)

/*
The boot check for admin-gated moves (requireGameAdministrator, gathering.go).

WithRequireAdmin and AdminPlayer both used to carry a "backward compatible"
branch: if the player state did not embed behaviors.GameAdministrator, the admin
check was skipped and the move was legal for every player. A move its author
marked admin-only was therefore open to everyone, with nothing said at boot or
at runtime. The fixtures below are dropInDelegate -- whose player state has
Seat and InactivePlayer but NO GameAdministrator -- plus one admin-gated move.
Before the check each of them built a GameManager without complaint.
*/

// moveKickPlayer is a game's own admin-only move. It adds no fields, so the
// property reader it inherits from AdminPlayer is complete and it needs no
// generated one.
type moveKickPlayer struct {
	AdminPlayer
}

func (m *moveKickPlayer) Apply(state boardgame.State) error {
	return nil
}

// requireAdminWithoutAdministratorDelegate gates CloseAllSeats on the game
// administrator in a game that has no administrator behavior.
type requireAdminWithoutAdministratorDelegate struct {
	dropInDelegate
}

func (g *requireAdminWithoutAdministratorDelegate) ConfigureMoves() []boardgame.MoveConfig {
	auto := NewAutoConfigurer(g)
	return Combine(
		g.dropInDelegate.ConfigureMoves(),
		AddForPhase(dropInPhaseSetUp,
			auto.MustConfig(new(CloseAllSeats),
				WithRequireAdmin(),
				WithTargetCount(0),
			),
		),
	)
}

// adminPlayerWithoutAdministratorDelegate configures an AdminPlayer-based move
// in a game that has no administrator behavior.
type adminPlayerWithoutAdministratorDelegate struct {
	dropInDelegate
}

func (g *adminPlayerWithoutAdministratorDelegate) ConfigureMoves() []boardgame.MoveConfig {
	auto := NewAutoConfigurer(g)
	return Combine(
		g.dropInDelegate.ConfigureMoves(),
		AddForPhase(dropInPhaseNormal,
			auto.MustConfig(new(moveKickPlayer),
				WithMoveName("Kick Player"),
			),
		),
	)
}

// adminPlayerWithAdministratorDelegate is the same AdminPlayer move in a game
// whose player state DOES embed behaviors.GameAdministrator. It is the control:
// a check that rejected every AdminPlayer move would pass the negative cases
// for the wrong reason.
type adminPlayerWithAdministratorDelegate struct {
	gatheringDelegate
}

func (g *adminPlayerWithAdministratorDelegate) ConfigureMoves() []boardgame.MoveConfig {
	auto := NewAutoConfigurer(g)
	return Combine(
		g.gatheringDelegate.ConfigureMoves(),
		AddForPhase(gatheringPhaseGathering,
			auto.MustConfig(new(moveKickPlayer),
				WithMoveName("Kick Player"),
			),
		),
	)
}

func TestAdminGatedMoveWithoutGameAdministratorRefusesToBoot(t *testing.T) {

	// Sanity: the game these fixtures extend boots, so the failures below are
	// caused by the admin-gated move and nothing else.
	if _, err := boardgame.NewGameManager(&dropInDelegate{}, memory.NewStorageManager()); err != nil {
		t.Fatalf("dropInDelegate should boot, got: %v", err)
	}

	tests := []struct {
		description string
		delegate    boardgame.GameDelegate
		moveName    string
		gate        string
	}{
		{
			"WithRequireAdmin on CloseAllSeats",
			&requireAdminWithoutAdministratorDelegate{},
			"Close All Seats",
			"WithRequireAdmin",
		},
		{
			"a move based on AdminPlayer",
			&adminPlayerWithoutAdministratorDelegate{},
			"Kick Player",
			"moves.AdminPlayer",
		},
	}

	for _, test := range tests {
		_, err := boardgame.NewGameManager(test.delegate, memory.NewStorageManager())
		if err == nil {
			t.Errorf("%s: a game whose player state has no GameAdministrator "+
				"booted without complaint; the move is admin-only on paper and "+
				"open to every player in fact", test.description)
			continue
		}
		for _, required := range []string{test.moveName, test.gate, "Embed behaviors.GameAdministrator"} {
			if !strings.Contains(err.Error(), required) {
				t.Errorf("%s: the boot error should contain %q so the author "+
					"knows which move and what to embed, got: %v", test.description, required, err)
			}
		}
	}
}

func TestAdminGatedMovesBootWithGameAdministrator(t *testing.T) {
	// closeAllSeatsDelegate is WithRequireAdmin on a player state that embeds
	// GameAdministrator.
	for description, delegate := range map[string]boardgame.GameDelegate{
		"WithRequireAdmin": &closeAllSeatsDelegate{},
		"AdminPlayer":      &adminPlayerWithAdministratorDelegate{},
	} {
		if _, err := boardgame.NewGameManager(delegate, memory.NewStorageManager()); err != nil {
			t.Errorf("%s: a game whose player state embeds GameAdministrator should boot, got: %v", description, err)
		}
	}
}

// TestMissingAdministratorIsNeverAllowedAtRuntime pins the runtime half. The
// boot check makes this state unreachable through NewGameManager, so the
// helpers are called directly on a state with no GameAdministrator: with the
// old "skip the check" branches both returned nil here.
func TestMissingAdministratorIsNeverAllowedAtRuntime(t *testing.T) {
	manager, err := boardgame.NewGameManager(&dropInDelegate{}, memory.NewStorageManager())
	if err != nil {
		t.Fatal("Couldn't create manager:", err)
	}
	game, err := manager.NewGame(2, nil, nil)
	if err != nil {
		t.Fatal("Couldn't create game:", err)
	}
	state := game.CurrentState()

	config := boardgame.PropertyCollection{configPropRequireAdmin: true}
	if err := checkRequireAdmin(config, state, boardgame.PlayerIndex(0)); err == nil {
		t.Error("checkRequireAdmin allowed a player in a game with no GameAdministrator")
	}
	if err := checkRequireAdmin(config, state, boardgame.AdminPlayerIndex); err != nil {
		t.Errorf("checkRequireAdmin should still allow the engine, got: %v", err)
	}

	move := &moveKickPlayer{}
	move.TargetPlayerIndex = 0
	if err := move.legalAdminPlayer(state, boardgame.PlayerIndex(0)); err == nil {
		t.Error("AdminPlayer allowed a player in a game with no GameAdministrator")
	}
}
