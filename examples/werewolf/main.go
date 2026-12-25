/*
Package werewolf implements a simplified Mafia/Werewolf game. This example
demonstrates the Table+Hand companion mode with asymmetric hidden-role
information: the projector (Table view) never sees anyone's role, while
each player's phone (Hand view) shows their own role privately.
*/
package werewolf

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/base"
	"github.com/jkomoros/boardgame/behaviors"
	"github.com/jkomoros/boardgame/legal"
	"github.com/jkomoros/boardgame/moves"
)

//go:generate boardgame-util codegen

type gameDelegate struct {
	base.GameDelegate
}

// delegateName is this package's name, which NewGameManager requires Name()
// to return. It is computed once, when the package is initialized, so that
// managers created concurrently read it without racing.
var delegateName = func() string {
	pathPieces := strings.Split(reflect.TypeFor[gameDelegate]().PkgPath(), "/")
	return pathPieces[len(pathPieces)-1]
}()

func (g *gameDelegate) Name() string {
	return delegateName
}

func (g *gameDelegate) Description() string {
	return "A hidden-role game where villagers try to find the werewolves among them"
}

func (g *gameDelegate) MinNumPlayers() int {
	return 4
}

func (g *gameDelegate) MaxNumPlayers() int {
	return 7
}

func (g *gameDelegate) DefaultNumPlayers() int {
	return 5
}

const (
	variantKeyTimedVoting = "timedvoting"
	timedVotingOff        = "off"
	timedVotingOn         = "on"
)

func (g *gameDelegate) Variants() boardgame.VariantConfig {
	return boardgame.VariantConfig{
		variantKeyTimedVoting: {
			VariantDisplayInfo: boardgame.VariantDisplayInfo{
				DisplayName: "Timed Voting",
				Description: "Resolve each day and night vote after 45 seconds, using the votes cast so far.",
			},
			Default: timedVotingOff,
			Values: map[string]*boardgame.VariantDisplayInfo{
				timedVotingOff: {DisplayName: "Off"},
				timedVotingOn:  {DisplayName: "45 seconds"},
			},
		},
	}
}

func (g *gameDelegate) CurrentPlayerIndex(state boardgame.ImmutableState) boardgame.PlayerIndex {
	game, _ := concreteStates(state)
	phase := game.Phase.Value()
	if phase == phaseDay || phase == phaseNight {
		// Simultaneous voting: any player may act.
		return boardgame.AnyPlayerIndex
	}
	// During gathering, no current player.
	return boardgame.ObserverPlayerIndex
}

func (g *gameDelegate) BeginSetUp(state boardgame.State, variant boardgame.Variant) error {
	_, players := concreteStates(state)

	// Initialize all player votes to -1 (no vote).
	for _, p := range players {
		p.DayVote = -1
		p.NightVote = -1
	}

	return nil
}

func timedVotingEnabled(state boardgame.ImmutableState) bool {
	return state.Game().Variant()[variantKeyTimedVoting] == timedVotingOn
}

// Role assignment deliberately does NOT happen in FinishSetUp: at that
// point no players have been seated, and slots that never fill would
// receive roles (a werewolf on an empty seat makes the game degenerate).
// Roles are assigned by moveBeginGame at the gathering→day transition,
// among active players only. See moves.go.

// CheckGameFinished implements the full delegate hook (rather than the
// simpler GameEndConditionMet) because werewolf's winners are a TEAM, not
// a score ranking: base.GameDelegate's default scoring would declare every
// seated player a winner. Winners are all members of the winning role —
// including eliminated teammates, per werewolf convention (a lynched
// villager still wins with the village).
func (g *gameDelegate) CheckGameFinished(state boardgame.ImmutableState) (finished bool, winners []boardgame.PlayerIndex) {
	game, players := concreteStates(state)

	// During gathering no roles are assigned yet, so aliveWerewolves
	// would be 0 and the "villagers win" condition would fire at game
	// creation. The game can't end before it begins.
	if game.Phase.Value() == phaseGathering {
		return false, nil
	}

	var aliveWerewolves, aliveVillagers int

	for _, p := range players {
		if behaviors.PlayerIsInactive(p) {
			continue
		}
		if p.Eliminated {
			continue
		}
		if p.Role.Value() == roleWerewolf {
			aliveWerewolves++
		} else {
			aliveVillagers++
		}
	}

	villagersWin := aliveWerewolves == 0
	werewolvesWin := !villagersWin && aliveWerewolves >= aliveVillagers

	if !villagersWin && !werewolvesWin {
		return false, nil
	}

	for i, p := range players {
		if behaviors.PlayerIsInactive(p) {
			continue
		}
		isWerewolf := p.Role.Value() == roleWerewolf
		if (villagersWin && !isWerewolf) || (werewolvesWin && isWerewolf) {
			winners = append(winners, boardgame.PlayerIndex(i))
		}
	}

	return true, winners
}

func (g *gameDelegate) Diagram(state boardgame.ImmutableState) string {
	game, players := concreteStates(state)

	var result []string

	phase := game.Phase.Value()
	var phaseName string
	switch phase {
	case phaseGathering:
		phaseName = "Gathering"
	case phaseDay:
		phaseName = "Day"
	case phaseNight:
		phaseName = "Night"
	}
	result = append(result, fmt.Sprintf("Phase: %s  Round: %d", phaseName, game.RoundNumber+1))
	result = append(result, "")

	for i, p := range players {
		if behaviors.PlayerIsInactive(p) {
			continue
		}
		line := fmt.Sprintf("Player %d", i)
		if p.Eliminated {
			line += " [ELIMINATED]"
		}
		roleName := "Villager"
		if p.Role.Value() == roleWerewolf {
			roleName = "Werewolf"
		}
		line += fmt.Sprintf(" (%s)", roleName)
		vote := voteForPhase(p, phase)
		if vote >= 0 {
			line += fmt.Sprintf(" -> voted for Player %d", vote)
		}
		result = append(result, line)
	}

	// Check win condition
	var aliveWerewolves, aliveVillagers int
	for _, p := range players {
		if behaviors.PlayerIsInactive(p) || p.Eliminated {
			continue
		}
		if p.Role.Value() == roleWerewolf {
			aliveWerewolves++
		} else {
			aliveVillagers++
		}
	}
	result = append(result, "")
	result = append(result, fmt.Sprintf("Alive: %d villagers, %d werewolves", aliveVillagers, aliveWerewolves))

	return strings.Join(result, "\n")
}

func (g *gameDelegate) GameStateConstructor() boardgame.ConfigurableSubState {
	return new(gameState)
}

func (g *gameDelegate) PlayerStateConstructor(playerIndex boardgame.PlayerIndex) boardgame.ConfigurableSubState {
	return &playerState{
		DayVote:   -1,
		NightVote: -1,
	}
}

func (g *gameDelegate) ConfigureMoves() []boardgame.MoveConfig {
	auto := moves.NewAutoConfigurer(g)

	return moves.Combine(
		moves.Add(
			auto.MustConfig(
				new(moves.SeatPlayer),
			),
		),
		// Gathering phase: wait for players to join.
		moves.AddOrderedForPhase(phaseGathering,
			moves.Optional(
				auto.MustConfig(
					new(moves.ActivateInactivePlayer),
					moves.WithMoveNameSuffix("Gathering"),
				),
			),
			auto.MustConfig(
				new(moves.WaitForEnoughPlayers),
				moves.WithMoveNameSuffix("Gathering"),
			),
			moves.Optional(
				auto.MustConfig(
					new(moves.InactivateEmptySeat),
					moves.WithMoveNameSuffix("Gathering"),
				),
			),
			auto.MustConfig(
				new(moveBeginGame),
				moves.WithMoveName("Begin Game"),
				moves.WithPhaseToStart(phaseDay, phaseEnum),
				moves.WithHelpText("Starts the day phase and assigns roles among seated players."),
			),
		),
		// Day and night phases share the same moves.
		// No ForceFinishTurn: werewolf uses simultaneous voting
		// (AnyPlayerIndex), so there's no "current player" whose turn
		// the host can skip. ForceFinishTurn requires CurrentPlayerSetter
		// which doesn't apply to simultaneous games.
		moves.AddForPhase(phaseDay,
			auto.MustConfig(
				new(moveCastVote),
				moves.WithLegalPreconditions(castVotePreconditions()...),
				moves.WithChoices("VoteTarget"),
				moves.WithHelpText("Vote for a player to eliminate."),
			),
			auto.MustConfig(
				new(moveResolveVotes),
				moves.WithHelpText("Tallies votes, eliminates the chosen player, and transitions to the next phase."),
			),
			auto.MustConfig(
				new(moveResolveVotesOnTimeout),
				moves.WithMoveName("Resolve Day Votes on Timeout"),
				moves.WithIsFixUp(false),
				moves.WithHelpText("Resolves the daytime deadline using votes cast so far."),
			),
		),
		moves.AddForPhase(phaseNight,
			auto.MustConfig(
				new(moveCastVote),
				moves.WithMoveName("Cast Night Vote"),
				moves.WithLegalPreconditions(castVotePreconditions()...),
				moves.WithMoveNameSanitization("self:visible,same-role:visible", "Hidden Action"),
				moves.WithChoices("VoteTarget"),
				moves.WithHelpText("Werewolves choose a target to eliminate."),
			),
			auto.MustConfig(
				new(moveResolveVotes),
				moves.WithMoveName("Resolve Night Votes"),
				moves.WithHelpText("Tallies werewolf votes, eliminates the target, and transitions to day."),
			),
			auto.MustConfig(
				new(moveResolveVotesOnTimeout),
				moves.WithMoveName("Resolve Night Votes on Timeout"),
				moves.WithIsFixUp(false),
				moves.WithHelpText("Resolves the nighttime deadline using votes cast so far."),
			),
		),
	)
}

func (g *gameDelegate) ConfigureDecks() map[string]*boardgame.Deck {
	// Werewolf has no decks/components.
	return nil
}

// castVotePreconditions is moveCastVote's declared legality, shared by the day
// and night installations. It runs after the base's contributed checks and
// before moveCastVote's LegalCustom. legal.Player() is the voter: the
// moves.AnyPlayer move's own player (the proposer, or the TargetPlayerIndex an
// admin votes for).
func castVotePreconditions() []legal.Spec {
	return []legal.Spec{
		legal.PlayerBoolAt(legal.Player(), "Eliminated", false).
			WithMessage(templateEliminatedCannotVote),
	}
}

const templateEliminatedCannotVote = "werewolf.eliminated_cannot_vote"

// ConfigureLegalTemplates supplies the exact legacy text for the declared
// eliminated-voter gate.
func (g *gameDelegate) ConfigureLegalTemplates() map[string]string {
	return map[string]string{
		templateEliminatedCannotVote: "eliminated players cannot vote",
	}
}

// NewDelegate is the primary entry point of the package.
func NewDelegate() boardgame.GameDelegate {
	return &gameDelegate{}
}
