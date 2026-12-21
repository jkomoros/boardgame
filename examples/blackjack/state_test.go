package blackjack

import (
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/components/playingcards"
	"github.com/jkomoros/boardgame/enum"
	"github.com/jkomoros/boardgame/storage/memory"
	"github.com/workfit/tester/assert"
)

func TestHandValue(t *testing.T) {

	manager, err := boardgame.NewGameManager(NewDelegate(), memory.NewStorageManager())

	assert.For(t).ThatActual(err).IsNil()

	chest := manager.Chest()

	deck := chest.Deck("cards")

	tests := []struct {
		components []boardgame.ImmutableComponentInstance
		expected   int
	}{
		{
			createHand(t, deck, playingcards.Rank2, playingcards.Rank3, playingcards.Rank4),
			9,
		},
		{
			createHand(t, deck, playingcards.RankAce),
			11,
		},
		{
			createHand(t, deck, playingcards.RankAce, playingcards.RankAce),
			12,
		},
		{
			createHand(t, deck, playingcards.RankJack, playingcards.RankKing, playingcards.RankAce),
			21,
		},
		// An ace with a ten-valued card is blackjack: the ace counts 11.
		{
			createHand(t, deck, playingcards.RankKing, playingcards.RankAce),
			21,
		},
		{
			createHand(t, deck, playingcards.Rank10, playingcards.RankAce),
			21,
		},
		{
			createHand(t, deck, playingcards.Rank5, playingcards.Rank5, playingcards.RankAce),
			21,
		},
		{
			createHand(t, deck, playingcards.Rank9, playingcards.RankAce, playingcards.RankAce),
			21,
		},
		// Promoting the ace would bust, so it stays 1.
		{
			createHand(t, deck, playingcards.Rank10, playingcards.Rank2, playingcards.RankAce),
			13,
		},
	}

	for i, test := range tests {
		result := handValue(test.components)

		if result != test.expected {
			t.Error("Test", i, "Failed. Got", result, "wanted", test.expected)
		}
	}
}

func createHand(t *testing.T, deck *boardgame.Deck, ranks ...enum.EnumKey) []boardgame.ImmutableComponentInstance {
	var result []boardgame.ImmutableComponentInstance

	givenCards := make(map[int]bool)

	for i, rank := range ranks {
		for i, c := range deck.Components() {

			//Skip cards we have already used
			if givenCards[i] {
				continue
			}

			card := c.Values().(*playingcards.Card)

			if card.Rank.Value() == rank {
				//Found one!
				result = append(result, c.ImmutableInstance(nil))
				givenCards[i] = true
				break
			}
		}
		if len(result) <= i {
			//Didn't find a card, must not be any left!
			panic("Wasn't possible to fulfill the cards you asked for")
		}
	}

	return result

}
