/*
Package memory is a simple example game based on memory--where players take turn
flipping over two cards, and keeping them if they match.
*/
package memory

// NOTE: legal/conformance_test.go builds fixture states from this game; renaming state properties breaks that suite.

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/base"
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
	return "Players flip over two cards at a time and keep any matches they find"
}

func (g *gameDelegate) DefaultNumPlayers() int {
	return 2
}

func (g *gameDelegate) MinNumPlayers() int {
	return 2
}

func (g *gameDelegate) MaxNumPlayers() int {
	return 6
}

func (g *gameDelegate) ConfigureComputedProperties() []boardgame.ComputedProperty {
	return []boardgame.ComputedProperty{
		boardgame.GlobalComputedBool("CurrentPlayerHasCardsToReveal", func(state boardgame.ImmutableState) bool {
			game, _ := concreteStates(state)
			return game.CurrentPlayerHasCardsToReveal()
		}),
	}
}

const (
	variantKeyNumCards = "numcards"
	variantKeyCardSet  = "cardset"
)

const (
	numCardsSmall  = "small"
	numCardsMedium = "medium"
	numCardsLarge  = "large"
)

const (
	cardSetAll     = "all"
	cardSetFoods   = "foods"
	cardSetAnimals = "animals"
	cardSetGeneral = "general"
)

func (g *gameDelegate) Variants() boardgame.VariantConfig {

	return boardgame.VariantConfig{
		variantKeyCardSet: {
			VariantDisplayInfo: boardgame.VariantDisplayInfo{
				DisplayName: "Card Set",
				Description: "Which theme of cards to use",
			},
			Default: cardSetAll,
			Values: map[string]*boardgame.VariantDisplayInfo{
				cardSetAll: {
					DisplayName: "All Cards",
					Description: "All cards mixed together",
				},
				cardSetFoods: {
					Description: "Food cards",
				},
				cardSetAnimals: {
					Description: "Animal cards",
				},
				cardSetGeneral: {
					Description: "Random cards with no particular theme",
				},
			},
		},
		variantKeyNumCards: {
			VariantDisplayInfo: boardgame.VariantDisplayInfo{
				DisplayName: "Number of Cards",
				Description: "How many cards to use? Larger numbers are more difficult.",
			},
			Default: numCardsMedium,
			Values: map[string]*boardgame.VariantDisplayInfo{
				numCardsMedium: {
					Description: "A default difficulty game",
				},
				numCardsSmall: {
					Description: "An easy game",
				},
				numCardsLarge: {
					Description: "A challenging game",
				},
			},
		},
	}
}

func (g *gameDelegate) GameStateConstructor() boardgame.ConfigurableSubState {
	return new(gameState)
}

func (g *gameDelegate) PlayerStateConstructor(playerIndex boardgame.PlayerIndex) boardgame.ConfigurableSubState {
	return new(playerState)
}

func (g *gameDelegate) BeginSetUp(state boardgame.State, variant boardgame.Variant) error {
	game, _ := concreteStates(state)

	game.CardSet = variant[variantKeyCardSet]

	switch variant[variantKeyNumCards] {
	case numCardsSmall:
		game.NumCards = 10
	case numCardsMedium:
		game.NumCards = 20
	case numCardsLarge:
		game.NumCards = 40
	default:
		game.NumCards = 20
	}

	if err := game.HiddenCards.SetSize(game.NumCards); err != nil {
		return errors.New("Couldn't set up hidden cards: " + err.Error())
	}
	if err := game.VisibleCards.SetSize(game.NumCards); err != nil {
		return errors.New("Couldn't set up revealed cards: " + err.Error())
	}

	return nil
}

func (g *gameDelegate) DistributeComponentToStarterStack(state boardgame.ImmutableState, c boardgame.Component) (boardgame.ImmutableStack, error) {
	game, _ := concreteStates(state)

	//For now, shunt all cards to UnusedCards. In FinishSetup we'll construct
	//the deck based on config.
	return game.UnusedCards, nil

}

func (g *gameDelegate) FinishSetUp(state boardgame.State) error {
	game, players := concreteStates(state)

	//First, shuffle unused cards to ensure a different set of cards that
	//adhere to config each time.

	game.UnusedCards.Shuffle()

	//Now, go assemble the deck by going through each component from the
	//front, seeing if it matches. If it does, put it in the HiddenCards array
	//and find its match and also put it in the HiddenCards. If it doesn't,
	//put it in the UnusedCardsScratch (along with its pair) to get it out of
	//the way.

	for game.HiddenCards.NumComponents() < game.NumCards {

		//The card to match.
		firstCard := game.UnusedCards.ComponentAt(0).Values().(*cardValue)

		//Now find its pair. If we keep it, we'll also keep its pair. If we
		//move it to scratch, we'll also move its pair to scratch.
		var pairCardIndex int

		for i := 1; i < game.UnusedCards.Len(); i++ {
			candidateCard := game.UnusedCards.ComponentAt(i).Values().(*cardValue)

			if candidateCard.Type == firstCard.Type {
				pairCardIndex = i
				break
			}
		}

		if pairCardIndex == 0 {
			//Uh oh, couldn't find the pair...

			return errors.New("unexpectedly unable to find the pair when sorting cards to include")
		}

		useCard := false

		if game.CardSet == cardSetAll {
			useCard = true
		} else if game.CardSet == firstCard.CardSet {
			useCard = true
		}

		//Doing the pair card first means that its index doesn't have to be
		//modified down by 1
		if useCard {
			if err := game.UnusedCards.ComponentAt(pairCardIndex).MoveToNextSlot(game.HiddenCards); err != nil {
				return errors.New("Couldn't move pair card to other slot: " + err.Error())
			}
			if err := game.UnusedCards.First().MoveToNextSlot(game.HiddenCards); err != nil {
				return errors.New("Couldn't move first card to other slot: " + err.Error())
			}
		} else {
			if err := game.UnusedCards.ComponentAt(pairCardIndex).SlideToLastSlot(); err != nil {
				return errors.New("Couldn't move pair card to end: " + err.Error())
			}
			if err := game.UnusedCards.First().SlideToLastSlot(); err != nil {
				return errors.New("Couldn't move first card to end: " + err.Error())
			}
		}

	}

	game.HiddenCards.Shuffle()

	players[0].CardsLeftToReveal = 2

	return nil
}

func (g *gameDelegate) Diagram(state boardgame.ImmutableState) string {
	game, players := concreteStates(state)

	var result []string

	result = append(result, "Board")

	for i, c := range game.Cards.ImmutableComponents() {

		value := fmt.Sprintf("%2d", i) + ": "

		if c == nil {
			value += "<empty>"
		} else {
			value += c.Values().(*cardValue).Type
		}

		result = append(result, "\t"+value)

	}

	result = append(result, "*****")

	for i, player := range players {
		playerName := "Player " + strconv.Itoa(i)
		if boardgame.PlayerIndex(i) == game.CurrentPlayer {
			playerName += " *CURRENT* " + strconv.Itoa(player.CardsLeftToReveal)
		}
		result = append(result, playerName)
		result = append(result, strconv.Itoa(player.WonCards.NumComponents()))
	}

	return strings.Join(result, "\n")
}

func (g *gameDelegate) GameEndConditionMet(state boardgame.ImmutableState) bool {
	game, _ := concreteStates(state)

	if game.Cards.NumComponents() > 0 {
		return false
	}

	return true
}

func (g *gameDelegate) PlayerScore(pState boardgame.ImmutableSubState) int {
	return pState.(*playerState).GameScore()
}

func (g *gameDelegate) ConfigureAgents() []boardgame.Agent {
	return []boardgame.Agent{
		&Agent{},
	}
}

// The names of the reveal and hide moves, which the agent and Capture Cards
// look up. They are constants, passed to WithMoveName below, rather than
// package variables saved from each ConfigureMoves call: concurrent managers
// all ran ConfigureMoves and raced to write them.
const (
	revealCardMoveName = "Reveal Card"
	hideCardMoveName   = "Hide Cards"
)

func (g *gameDelegate) ConfigureMoves() []boardgame.MoveConfig {

	auto := moves.NewAutoConfigurer(g)

	revealCardConfig := auto.MustConfig(
		new(moveRevealCard),
		moves.WithMoveName(revealCardMoveName),
		moves.WithChoices("CardIndex", moves.FromGameStack("HiddenCards")),
		moves.WithHelpText("Reveals the card at the specified location"),
		// Reveal Card IS moves.MoveComponentToSlot -- "move the card the
		// player named out of HiddenCards and into the mirrored slot of
		// VisibleCards" -- so the verb supplies both stacks, the transfer, and
		// the slot check. The mirrored layout (one index means both "this card
		// here" and "that slot there") is what WithSourceSlotField names.
		moves.WithSourceProperty("game.HiddenCards"),
		moves.WithDestinationProperty("game.VisibleCards"),
		moves.WithSourceSlotField("CardIndex"),
		// Contributed atoms run base-first, so the verb's own mayMoveToSlot
		// check would otherwise run BEFORE this game's gates and its generic
		// message would replace "that card has already been revealed". This
		// pair is the framework's remedy for exactly that: suppress the
		// defining atom so it stops running first, then re-author it (here as
		// its mirrored-layout spelling, MayMoveToSameSlot, which carries the
		// same "mayMoveToSlot" name) in the position this game wants. Boot
		// refuses a suppression that never puts the atom back.
		moves.WithoutLegalPrecondition(moves.PreconditionMayMoveToSlot),
		// Declarative migration (design spec §8's flagship acid test):
		// Legal() is deleted (see moves.go); this plan replaces it exactly,
		// in the same order the old imperative chain ran (CurrentPlayer's
		// proposer check is contributed automatically, then these three in
		// declaration order).
		moves.WithLegalPreconditions(
			legal.PropAtLeast("player.CardsLeftToReveal", 1).WithMessage("reveal.no_cards_left"),
			legal.RevealableCardAt("game.HiddenCards", "game.VisibleCards", "move.CardIndex"),
			legal.MayMoveToSameSlot("game.HiddenCards", "game.VisibleCards", "move.CardIndex"),
		),
	)

	hideCardConfig := auto.MustConfig(
		new(moveHideCards),
		moves.WithMoveName(hideCardMoveName),
		moves.WithHelpText("After the current player has revealed both cards and tried to memorize them, this move hides the cards so that play can continue to next player."),
		// Declarative migration (Workstream 9 re-migration): Legal() is
		// deleted (see moves.go); its two gates are now these preconditions,
		// in the same order the old imperative chain ran (CurrentPlayer's
		// proposer check is contributed automatically first). PropCompare
		// with "<=",0 (not PropEquals ==,0: there is no PropAtMost, and == would
		// wrongly reject a negative value the imperative `>0` treats as legal)
		// mirrors `if CardsLeftToReveal > 0 { fail }`; StackNotEmpty mirrors
		// `if VisibleCards.NumComponents() < 1 { fail }`.
		moves.WithLegalPreconditions(
			legal.PropCompare("player.CardsLeftToReveal", "<=", 0).WithMessage("hide.cards_still_to_reveal"),
			legal.StackNotEmpty("game.VisibleCards").WithMessage("hide.no_cards_to_hide"),
		),
	)

	return moves.Add(
		auto.MustConfig(
			new(moves.SeatPlayer),
		),
		// moves.SeatPlayer marks newly seated players as Inactive (players in
		// the middle of a round shouldn't join it). Memory has no rounds or
		// phases, so per moves.ActivateInactivePlayer's doc this move should
		// "ALWAYS be legal": a seated player is immediately activated and
		// included in play. Without it every seated player stays inactive
		// forever, PlayerIndex.Valid is false for all of them, and every
		// CurrentPlayer-based move (Reveal Card, Hide Cards) is permanently
		// illegal — the game deadlocks the moment auto-seating fills seats.
		auto.MustConfig(
			new(moves.ActivateInactivePlayer),
		),
		revealCardConfig,
		hideCardConfig,
		auto.MustConfig(
			new(moves.FinishTurn),
		),
		auto.MustConfig(
			new(moveCaptureCards),
			moves.WithHelpText("If two cards are showing and they are the same type, capture them to the current player's hand."),
			moves.WithLegalPreconditions(
				legal.StackCount("game.VisibleCards", legal.OpEqual, 2).WithMessage("memory.two_cards_required"),
				legal.ComponentPropsEqual(legal.FirstOccupied("game.VisibleCards"), legal.OccupiedOrdinal("game.VisibleCards", 1), "Type").WithMessage("memory.cards_must_match"),
			),
		),
		auto.MustConfig(
			new(moveStartHideCardsTimer),
			moves.WithHelpText("If two cards are showing and they are not the same type and the timer is not active, start a timer to automatically hide them."),
			moves.WithLegalPreconditions(
				legal.StackCount("game.VisibleCards", legal.OpEqual, 2).WithMessage("memory.two_cards_required"),
				legal.ComponentPropsNotEqual(legal.FirstOccupied("game.VisibleCards"), legal.OccupiedOrdinal("game.VisibleCards", 1), "Type").WithMessage("memory.cards_must_differ"),
			),
		),
	)
}

// ConfigureLegalTemplates supplies the game-specific template keys the
// declarative migrations override (design spec §8): moveRevealCard's
// PropAtLeast default message ("requires at least {min}...") is generic, so
// the CardsLeftToReveal check overrides it with the exact legacy string from
// the pre-migration Legal() body. RevealableCardAt and MayMoveToSlot's Fail
// branches are NOT overridden here: legal.DefaultTemplates() already carries
// "there is no card at that index" / "that card has already been revealed"
// (legal.TemplateNoCardHere / legal.TemplateAlreadyRevealed) verbatim, and
// MayMoveToSlot's default "{detail}" template passes through the underlying
// MayMoveToSlot error text unchanged — both already match the legacy strings
// byte-for-byte with no override needed. moveHideCards (Workstream 9)
// likewise overrides both its gates: PropCompare's default ("requires the
// current value ({value}) to be {op} {n}") and StackNotEmpty's default
// ("requires the stack to not be empty") are generic, so hide.* restore the
// exact legacy strings ("You still have to reveal more cards before your turn
// is over" / "no cards left to hide").
func (g *gameDelegate) ConfigureLegalTemplates() map[string]string {
	return map[string]string{
		"reveal.no_cards_left":       "You have no cards left to reveal this turn",
		"hide.cards_still_to_reveal": "You still have to reveal more cards before your turn is over",
		"hide.no_cards_to_hide":      "no cards left to hide",
		"memory.two_cards_required":  "there aren't two cards showing",
		"memory.cards_must_match":    "The two revealed cards are not of the same type",
		"memory.cards_must_differ":   "The two revealed cards are of the same type",
	}
}

func (g *gameDelegate) ConfigureDecks() map[string]*boardgame.Deck {
	return map[string]*boardgame.Deck{
		cardsDeckName: newDeck(),
	}
}

// NewDelegate is the primary entrypoint to this package. It returns a
// GameDelegate that configures a memory game.
func NewDelegate() boardgame.GameDelegate {
	return &gameDelegate{}
}
