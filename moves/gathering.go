package moves

import (
	"errors"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/behaviors"
)

// GatheringMoves auto-detects which selection behaviors are present on the
// player state and returns corresponding move configs. It inspects the example
// player state for [behaviors.HasPlayerTeam], [behaviors.HasPlayerRole], and
// [behaviors.HasPlayerColor], returning configs for [SelectTeam], [SelectRole],
// and [SelectColor] respectively.
//
// Usage:
//
//	moves.AddForPhase(phaseGathering, moves.GatheringMoves(auto)...)
//
// Returns nil (empty slice) if no selection behaviors are detected. AddForPhase
// with an empty slice is a no-op, so calling GatheringMoves is always safe.
//
// For more control over individual move configuration (e.g., WithUnique on
// SelectRole), configure moves directly instead of using this helper.
// selectionIsUnique is the shared logic for checking whether uniqueness should
// be enforced on a selection move. It checks both WithUnique (opt-in) and
// WithAllowDuplicates (opt-out), with defaultUnique determining behavior when
// neither is set. This allows both options to work on all selection moves.
// checkRequireAdmin verifies that the proposer is the game administrator, if
// the move was configured with WithRequireAdmin. Returns nil if the check
// passes or is not configured. Used by CloseAllSeats.
//
// A player state with no [behaviors.GameAdministrator] has no administrator,
// so nobody but the engine passes. That state is not reachable in a booted
// game -- validateRequireAdminConfiguration refuses it at NewGameManager --
// and it is deliberately NOT treated as "allowed": an admin-only move that
// quietly opens to everyone is the failure this pair of checks exists to rule
// out.
func checkRequireAdmin(config boardgame.PropertyCollection, state boardgame.ImmutableState, proposer boardgame.PlayerIndex) error {
	if !requiresAdmin(config) {
		return nil
	}

	// AdminPlayerIndex always passes (engine-initiated actions)
	if proposer == boardgame.AdminPlayerIndex {
		return nil
	}

	if proposer < 0 {
		return errors.New("only the game administrator can make this move")
	}

	// PlayerIsAdmin is false for a player state without GameAdministrator.
	if !behaviors.PlayerIsAdmin(state.ImmutablePlayerStates()[proposer]) {
		return errors.New("only the game administrator can make this move")
	}
	return nil
}

// requiresAdmin reports whether the configuration carries WithRequireAdmin.
func requiresAdmin(config boardgame.PropertyCollection) bool {
	requireAdmin, _ := config[configPropRequireAdmin].(bool)
	return requireAdmin
}

// requireGameAdministrator is the shared boot check behind every admin-gated
// move: the player state must embed [behaviors.GameAdministrator], because
// that flag is the only thing an admin gate can consult. what names the gate
// for the error; NewGameManager prefixes the move's name.
func requireGameAdministrator(exampleState boardgame.ImmutableState, what string) error {
	player := exampleState.ImmutablePlayerStates()[0]
	if _, ok := player.(behaviors.HasGameAdministrator); !ok {
		return errors.New(what + " restricts this move to the game administrator, but the player state does not implement behaviors.HasGameAdministrator, so no player could ever be the administrator. Embed behaviors.GameAdministrator in your player state")
	}
	return nil
}

// validateRequireAdminConfiguration is the boot half of WithRequireAdmin. It
// runs from [Default.ValidConfiguration], which every move that accepts the
// option chains to.
func validateRequireAdminConfiguration(config boardgame.PropertyCollection, exampleState boardgame.ImmutableState) error {
	if !requiresAdmin(config) {
		return nil
	}
	return requireGameAdministrator(exampleState, "WithRequireAdmin")
}

func selectionIsUnique(config boardgame.PropertyCollection, defaultUnique bool) bool {
	// Explicit WithUnique overrides everything
	if val, ok := config[configPropUnique]; ok {
		if boolVal, ok := val.(bool); ok {
			return boolVal
		}
	}
	// Explicit WithAllowDuplicates overrides default
	if val, ok := config[configPropAllowDuplicates]; ok {
		if boolVal, ok := val.(bool); ok {
			return !boolVal
		}
	}
	return defaultUnique
}

func GatheringMoves(auto *AutoConfigurer) []boardgame.MoveConfig {
	exampleState := auto.delegate.Manager().ExampleState()
	playerState := exampleState.ImmutablePlayerStates()[0]

	var result []boardgame.MoveConfig

	if _, ok := playerState.(behaviors.HasPlayerTeam); ok {
		result = append(result, auto.MustConfig(new(SelectTeam)))
	}
	if _, ok := playerState.(behaviors.HasPlayerRole); ok {
		result = append(result, auto.MustConfig(new(SelectRole)))
	}
	if _, ok := playerState.(behaviors.HasPlayerColor); ok {
		result = append(result, auto.MustConfig(new(SelectColor)))
	}

	return result
}
