package moves

import (
	"errors"
	"strconv"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/legal"
	"github.com/jkomoros/boardgame/moves/interfaces"
)

// We can keep these private because embedders already will have the interface
// satisfied so don't need to be confused by them.
type roundRobinStarterPlayer interface {
	RoundRobinStarterPlayer(state boardgame.ImmutableState) boardgame.PlayerIndex
}
type playerConditionMet interface {
	//PlayerConditionMet should return whether the condition for the round
	//robin to be over has been met for this player.
	PlayerConditionMet(playerState boardgame.ImmutableSubState) bool
}

/*

RoundRobin is a complicated type of move because a lot of complicated logic
has to be included in its Legal() and Apply(). It doesn't use
TargetPlayerIndex, because DefaultsForState doesn't get a chance to modify the
underlying state, and figuring out the next index to apply on is a non-trivial
calculation.

In addition, we don't want an explicit StartRoundRobin move, which means that
RoundRobin itself is responsible for signaling that it is active and when it
is done.

The first round robin sees that HasStartedRoundRobin is false, and is
therefore legal. (It also verifies that the last round robin is not equal to
its move name, to avoid situations where the round robin is over and it just
starts back up again).

RoundRobinLastPlayer is alway set to the last round robin
move that was applied.

The first Apply() sets up the RoundRobin by configuring all of the various
properties and signaling thta RoundRobinHasStarted is true.

RoundRobin.Legal() and RoundRobin.Apply() both have to keep track of the next
player to apply to. It is the LastPlayer, played forward until we find a
player whose ConditionMet returns nil.

When we apply it, we apply the action and update LastPlayer to this player
index. If searching forward fro the LastPlayer to our index either ended on
the original player or passed over them, then RoundCount is incremented.

After applying, we check the legal logic again. If we're the last move in the
round robin we finalize it by setting the properties to signal the round robin
is over.

*/

/*
RoundRobin is a type of move that goes around every player one by one and does
some action. Other moves in this package embed RoundRobin, and it's more
common to use those directly.

Round Robin moves start at a given player and goes around. It will skip
players for whom move.PlayerConditionMet() has already returned
true. When it finds a player whose end condition is not met, it will apply
RoundRobinAction() to them, and then advance to the next player. Every time it
makes a circuit around the list of players, it will increment
RoundRobinRoundCount. By default, once all players have had their player
conditions met (that is, no player is legal to select) the round robin's will
be done applying: its ConditionMet will return nil.

Round Robin keeps track of various properties on the gameState by using the
RoundRobinProperties interface. Generally it's easiest to simply embed the
RoundRobinGameStateProperties struct in your GameState anonymously to
implement the interface automatically.

The embeding move should implement interfaces.RoundRobinActioner.

boardgame:codegen
*/
type RoundRobin struct {
	ApplyUntil
}

// RoundRobinStarterPlayer by default will return delegate.CurrentPlayer.
// Override this method if you want a different starter.
func (r *RoundRobin) RoundRobinStarterPlayer(state boardgame.ImmutableState) boardgame.PlayerIndex {
	return state.Manager().Delegate().CurrentPlayerIndex(state).EnsureValid(state)
}

// ConditionMet  goes around and returns nil if all players have had their
// player condition met, meaning that there are no more legal players to
// select. Because this condition is almost always an important base no matter
// the other conditions you are considering (it's not possible to select
// players who have already had their player condition met), if you override
// CondtionMet you should also call this implementation.
func (r *RoundRobin) ConditionMet(state boardgame.ImmutableState) error {
	conditionsMet, ok := r.Info().ConcreteMove().(playerConditionMet)

	if !ok {
		//This should be extremely rare since we ourselves have the right method.
		return errors.New("RoundRobin concrete move unexpectedly did not have PlayerConditionMet method")
	}

	for i, player := range state.ImmutablePlayerStates() {
		if !conditionsMet.PlayerConditionMet(player) {
			return errors.New("Player " + strconv.Itoa(i) + " does not have their player condition met.")
		}
	}

	return nil
}

// PlayerConditionMet is called for each playerState. When advancing
// to the next player, round robin will only pick a player whose condition has
// not yet been met. Once all players have their PlayerconditionMet, then the
// RoundRobin's ConditionMet will return nil, signaling that the RoundRobin is
// done. By default this will return false. If you will use RoundRobin directly
// (as opposed to RoundRobinNumRounds) you will want to override this otherwise
// it will get in an infinite loop.
func (r *RoundRobin) PlayerConditionMet(playerState boardgame.ImmutableSubState) bool {
	return false
}

// roundRobinHasStarted returns true if the gameState RoundRobin properties are not their sentinel values.
func (r *RoundRobin) roundRobinHasStarted(state boardgame.ImmutableState) bool {
	roundRobiner, ok := state.ImmutableGameState().(interfaces.RoundRobinProperties)

	if !ok {
		return false
	}

	return roundRobiner.RoundRobinHasStarted()
}

// startRoundRobin should be called if roundRobinHasStarted is false.
func (r *RoundRobin) startRoundRobin(state boardgame.State) error {

	roundRobiner, ok := state.GameState().(interfaces.RoundRobinProperties)

	if !ok {
		return errors.New("GameState unexpectedly did not implement RoundRobiner interface")
	}

	starter, ok := r.Info().ConcreteMove().(roundRobinStarterPlayer)

	if !ok {
		//This should be extremely rare, because if we're embedded in it then
		//the struct should have it.
		return errors.New("The concrete move unexpectedly didn't have RoundRobinStarterPlayer")
	}

	starterPlayer := starter.RoundRobinStarterPlayer(state)

	roundRobiner.SetRoundRobinLastPlayer(starterPlayer.Previous(state))
	roundRobiner.SetRoundRobinStarterPlayer(starterPlayer)
	roundRobiner.SetRoundRobinRoundCount(0)
	roundRobiner.SetRoundRobinHasStarted(true)

	return nil
}

// finishRoundRobin should be called in the Apply method of the last round robin move.
func (r *RoundRobin) finishRoundRobin(state boardgame.State) error {
	roundRobiner, ok := state.GameState().(interfaces.RoundRobinProperties)

	if !ok {
		return errors.New("GameState unexpectedly did not implement RoundRobiner interface")
	}

	roundRobiner.SetRoundRobinHasStarted(false)

	return nil
}

// nextPlayerIndex returns the next playerIndex that the round robin will
// operate on.  Also returns roundSkip true if the player we end on is the
// first player in the round robin, or if we skipped over them to find the next
// valid player.
func (r *RoundRobin) nextPlayerIndex(state boardgame.ImmutableState) (player boardgame.PlayerIndex, roundSkip bool) {

	var currentPlayer boardgame.PlayerIndex

	roundRobiner, ok := state.ImmutableGameState().(interfaces.RoundRobinProperties)

	if !ok {
		return boardgame.ObserverPlayerIndex, true
	}

	if r.roundRobinHasStarted(state) {

		currentPlayer = roundRobiner.RoundRobinLastPlayer().EnsureValid(state)
	} else {

		starterPlayer, ok := r.Info().ConcreteMove().(roundRobinStarterPlayer)

		if !ok {
			return boardgame.ObserverPlayerIndex, true
		}

		currentPlayer = starterPlayer.RoundRobinStarterPlayer(state).EnsureValid(state).Previous(state)
	}

	//A game with no current player (the starter is ObserverPlayerIndex, which
	//EnsureValid, Previous and Next all leave alone) has no player to land on.
	//Say so rather than indexing the player list with a sentinel below.
	if currentPlayer < 0 || int(currentPlayer) >= len(state.ImmutablePlayerStates()) {
		return boardgame.ObserverPlayerIndex, true
	}

	//If the PlayerConditionMet for that player is already true, we know that
	//we shouldn't land on them. Cycle around until we find one for which
	//PlayerConditionMet returns false, unless none of them are true, in which
	//case just leave it with the original target.

	//RoundRobin moves whose Finished() routine look for something other than
	//PlayerConditionMet will still work fine, because their
	//PlayerConditionMet will always return false.

	conditionsMet, ok := r.Info().ConcreteMove().(playerConditionMet)

	if !ok {
		//This should be extremely rare since we ourselves have the right method.
		return boardgame.ObserverPlayerIndex, true
	}

	counter := 0
	roundSkip = false

	//Advance around, but if we loop back just leave it.
	for counter <= len(state.ImmutablePlayerStates()) {

		currentPlayer = currentPlayer.Next(state)

		if currentPlayer == roundRobiner.RoundRobinStarterPlayer().EnsureValid((state)) {
			roundSkip = true
		}

		if !conditionsMet.PlayerConditionMet(state.ImmutablePlayerStates()[currentPlayer]) {
			break
		}

		counter++
	}

	if counter > len(state.ImmutablePlayerStates()) {
		//No players are legal
		return currentPlayer, true
	}

	return currentPlayer, roundSkip

}

// ValidConfiguration verifies that GameState implements
// interfaces.RoundRobinProperties, and that move implements PlayerConditionMet,
// as well as RoundRobinActioner.
func (r *RoundRobin) ValidConfiguration(exampleState boardgame.State) error {

	if err := r.ApplyUntil.ValidConfiguration(exampleState); err != nil {
		return err
	}

	if _, ok := exampleState.GameState().(interfaces.RoundRobinProperties); !ok {
		return errors.New("GameState does not implement RoundRobiner interface")
	}

	if _, ok := r.Info().ConcreteMove().(roundRobinStarterPlayer); !ok {
		return errors.New("Embedding move doesn't implement RoundRobinStarterPlayer")
	}

	if _, ok := r.Info().ConcreteMove().(playerConditionMet); !ok {
		return errors.New("Embedding move doesn't implement PlayerConditionMet")
	}

	embeddingMove := r.Info().ConcreteMove()

	if _, ok := embeddingMove.(interfaces.RoundRobinActioner); !ok {
		return errors.New("Embedding move doesn't implement RoundRobinActioner")
	}

	return nil
}

// lastMoveName returns the name of the last move that was applied to this game.
func (r *RoundRobin) lastMoveName(state boardgame.ImmutableState) string {
	moves := state.Game().MoveRecords(state.Version())

	if len(moves) == 0 {
		return ""
	}

	return moves[len(moves)-1].Name
}

// Legal is a complex implementation because it needs to figure out when to
// start the round robin. In general you do not want to override this.
func (r *RoundRobin) Legal(state boardgame.ImmutableState, proposer boardgame.PlayerIndex) error {

	//We run the base legal first to see if this phase is even legal for us.
	//We can't run ApplyUntil until later, because it will say it's not legal
	//if the round robin hasn't started.
	if err := r.Default.Legal(state, proposer); err != nil {
		return err
	}
	if legalPlanOwnsChain(state, r.Name(), PreconditionRoundRobin) {
		return nil
	}
	return r.legalRoundRobin(state, proposer)
}

// legalRoundRobin is RoundRobin's own legality beyond the move it embeds: the
// whole started/not-started conditional, as one check. The frozen chain runs
// it after the super-call; an opted-in move's plan runs it as the contributed
// PreconditionRoundRobin atom instead.
func (r *RoundRobin) legalRoundRobin(state boardgame.ImmutableState, proposer boardgame.PlayerIndex) error {

	if !r.roundRobinHasStarted(state) {

		//If the round robin hasn't started, it's legal to start--as long as
		//the last move applied was not us (otherwise we'd just infinite loop
		//in them).

		if r.Info().ConcreteMove().Info().Name() == r.lastMoveName(state) {
			return errors.New("can't start this round robin move because the last move was also part of this round robin")
		}

		return nil
	}

	//We do ApplyUntil's condition check down here because ConditionMet will
	//be true before the game starts in many cases. This calls ApplyUntil's own
	//check directly rather than ApplyUntil.Legal: that would re-run
	//Default.Legal, which already passed above for the same state and
	//proposer (and, for an opted-in move, would re-enter the plan this check
	//is part of).
	if err := r.legalApplyUntil(state, proposer); err != nil {
		return err
	}

	//If the round robin has started, then it's legal--as soon as it isn't
	//legal, we've turned off the round robing.

	return nil
}

// ContributedPreconditions is Default's contribution followed by RoundRobin's
// own conditional check. It deliberately does not include ApplyUntil's atom:
// RoundRobin only consults that condition once the round robin has started,
// inside its own check.
func (r *RoundRobin) ContributedPreconditions() []legal.Spec {
	return append(r.Default.ContributedPreconditions(), FrameworkPrecondition(PreconditionRoundRobin))
}

// Apply is a complex implementation because it needs to figure out when the
// round is already over and handle complicated signalling about who the next
// player is. In general you do not want to override this.
func (r *RoundRobin) Apply(state boardgame.State) error {

	if !r.roundRobinHasStarted(state) {
		if err := r.startRoundRobin(state); err != nil {
			return errors.New("Couldn't start round robin: " + err.Error())
		}
	}

	conditionMetter, ok := r.Info().ConcreteMove().(interfaces.ConditionMetter)

	if !ok {
		return errors.New("Concrete move unexpectedly did not implement condition met")
	}

	if conditionMetter.ConditionMet(state) == nil {
		//The round robin's condition is already met the moment it starts, so
		//there is genuinely no player to act on (a zero-iteration round robin).
		//This happens, for example, when a DealComponentsUntilPlayerCountReached
		//targets a count that every player already satisfies (e.g. a target of 0
		//for every dealt player mat). We can't detect this in Legal(): for
		//RoundRobinNumRounds subclasses ConditionMet depends on
		//RoundRobinRoundCount, which is only reset to 0 by startRoundRobin()
		//above, so before starting it still holds the stale count from the
		//previous round robin. Now that we've started (and reset the count),
		//finish cleanly rather than erroring. The move record we leave behind
		//makes Legal()'s last-move-name guard refuse to restart us, so fixup
		//convergence moves on instead of looping.
		if err := r.finishRoundRobin(state); err != nil {
			return errors.New("Couldn't finish empty round robin: " + err.Error())
		}
		return nil
	}

	nextPlayer, _ := r.nextPlayerIndex(state)

	if nextPlayer < 0 {
		return errors.New("there is no player for the round robin to act on")
	}

	actioner, ok := r.Info().ConcreteMove().(interfaces.RoundRobinActioner)

	if !ok {
		return errors.New("Embedding move doesn't implement RoundRobinActioner")
	}

	playerToAction := state.PlayerStates()[nextPlayer]

	if err := actioner.RoundRobinAction(playerToAction); err != nil {
		return errors.New("RoundRobinAction returned error: " + err.Error())
	}

	roundRobiner, ok := state.GameState().(interfaces.RoundRobinProperties)

	if !ok {
		return errors.New("GameState does not implement RoundRobiner interface")
	}

	roundRobiner.SetRoundRobinLastPlayer(nextPlayer)

	nextPlayer, roundSkip := r.nextPlayerIndex(state)

	if roundSkip {
		roundRobiner.SetRoundRobinRoundCount(roundRobiner.RoundRobinRoundCount() + 1)
	}

	if conditionMetter.ConditionMet(state) == nil {
		if err := r.finishRoundRobin(state); err != nil {
			return errors.New("Couldn't finish round robin when it was done: " + err.Error())
		}
	}

	return nil

}

// FallbackName returns "Round Robin"
func (r *RoundRobin) FallbackName(m *boardgame.GameManager) string {
	return "Round Robin"
}

// FallbackHelpText returns "A round robin move that continues until
// every player's condition is met."
func (r *RoundRobin) FallbackHelpText() string {
	return "A round robin move that continues until every player's condition is met."
}

type numRoundser interface {
	NumRounds(state boardgame.ImmutableState) int
}

// RoundRobinNumRounds is a subclass of RoundRobin whose ConditionMet checks
// whether RoundRobinRoundCount is greater than or equal to NumRounds(), and if
// it is ends immediately. NumRounds() defaults to 1; if you want to have
// multiple rounds, override NumRounds().
//
//boardgame:codegen
type RoundRobinNumRounds struct {
	RoundRobin
}

// ValidConfiguration verifies that NumRound exists and does not return a
// negative value.
func (r *RoundRobinNumRounds) ValidConfiguration(exampleState boardgame.State) error {
	if err := r.RoundRobin.ValidConfiguration(exampleState); err != nil {
		return err
	}

	numRounds, ok := r.Info().ConcreteMove().(numRoundser)

	if !ok {
		return errors.New("embeddingMove unexpectedly did not implement NumRounds")
	}

	if numRounds.NumRounds(exampleState) < 0 {
		return errors.New("NumRounds returned a negative number, signaling an error")
	}

	return nil
}

// NumRounds should return the RoundRobinRoundCount that we are targeting. As
// soon as that RoundCount is reached, our ConditionMet will start returning
// nil, signaling the Round Robin is over. Will return the value passed via
// WithNumRounds to auto.Config, or 1 by default.
func (r *RoundRobinNumRounds) NumRounds(state boardgame.ImmutableState) int {
	config := r.CustomConfiguration()

	val, ok := config[configPropNumRounds]

	if !ok {
		//No configuration provided, just return default
		return 1
	}

	intVal, ok := val.(int)

	if !ok {
		//signal error
		return -1
	}

	return intVal
}

// ConditionMet will check if the round count has been reached; if it has it
// will return nil immediately. Otherwise it will fall back on RoundRobin's
// base ConditionMet, returning nil if no players are left to act upon.
func (r *RoundRobinNumRounds) ConditionMet(state boardgame.ImmutableState) error {
	numRounds, ok := r.Info().ConcreteMove().(numRoundser)

	if !ok {
		//Unexpected!
		return nil
	}

	roundRobiner, ok := state.ImmutableGameState().(interfaces.RoundRobinProperties)

	if !ok {
		return nil
	}

	if roundRobiner.RoundRobinRoundCount() >= numRounds.NumRounds(state) {
		return nil
	}

	return r.RoundRobin.ConditionMet(state)

}

// FallbackName returns "Round Robin INT Rounds", where INT is
// NumRounds().
func (r *RoundRobinNumRounds) FallbackName(m *boardgame.GameManager) string {

	numRounds, ok := r.Info().ConcreteMove().(numRoundser)

	if !ok {
		return "Round Robin Num Rounds"
	}

	return "Round Robin " + strconv.Itoa(numRounds.NumRounds(m.ExampleState())) + " Rounds"
}

// FallbackHelpText returns "A round robin move that makes INT
// circuits.", where INT is NumRounds().
func (r *RoundRobinNumRounds) FallbackHelpText() string {
	numRounds, ok := r.Info().ConcreteMove().(numRoundser)

	if !ok {
		return "A round robin move that makes some number of circuits."
	}
	//Ideally we'd send an actual state here just in case it was needed, but :shrug:
	return "A round robin move that makes " + strconv.Itoa(numRounds.NumRounds(nil)) + " circuits."
}
