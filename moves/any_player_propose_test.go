package moves

import (
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/workfit/tester/assert"
)

/*
Fences for AnyPlayer's propose-time target defaulting
(docs/superpowers/specs/2026-12-21-anyplayer-propose-time-target-design.md).

AnyPlayer.Legal used to write the proposer into an unset (ObserverPlayerIndex)
TargetPlayerIndex. Legality then depended on who asked first: the server's
LegalForAnyone (Legal as AdminPlayerIndex) passed only if a player's Legal had
already run on the same move instance. Legal is now a pure function of
(state, move, proposer); the target is filled in at propose time.
*/

func newAnyPlayerActorManager(t *testing.T, optIn bool) *boardgame.GameManager {
	t.Helper()
	installer := func(manager *boardgame.GameManager) []boardgame.MoveConfig {
		auto := NewAutoConfigurer(manager.Delegate())
		if optIn {
			return Add(auto.MustConfig(new(moveAnyPlayerActor), WithMoveName("Any Player Actor"), WithLegalPreconditions()))
		}
		return Add(auto.MustConfig(new(moveAnyPlayerActor), WithMoveName("Any Player Actor")))
	}
	manager, err := newGameManager(installer)
	if err != nil {
		t.Fatalf("boot: %v", err)
	}
	return manager
}

func describeVerdict(err error) string {
	if err == nil {
		return "legal"
	}
	return err.Error()
}

// TestAnyPlayerLegalityIndependentOfQueryOrder fails on the pre-fix code: the
// admin verdict on a fresh move changes once any player's Legal has run on it.
func TestAnyPlayerLegalityIndependentOfQueryOrder(t *testing.T) {
	for _, optIn := range []bool{false, true} {
		manager := newAnyPlayerActorManager(t, optIn)
		game, err := manager.NewDefaultGame()
		assert.For(t).ThatActual(err).IsNil()
		state := game.CurrentState()

		proposers := []boardgame.PlayerIndex{boardgame.AdminPlayerIndex, boardgame.ObserverPlayerIndex, 0, 1, 2, 3}

		// The verdict for each proposer, each asked on its own fresh move.
		fresh := make(map[boardgame.PlayerIndex]string)
		for _, proposer := range proposers {
			move := game.MoveByName("Any Player Actor").(*moveAnyPlayerActor)
			fresh[proposer] = describeVerdict(move.Legal(state, proposer))
		}

		// Ask every proposer, in both orders, on one shared move instance.
		for _, order := range [][]boardgame.PlayerIndex{proposers, {3, 2, 1, 0, boardgame.ObserverPlayerIndex, boardgame.AdminPlayerIndex}} {
			move := game.MoveByName("Any Player Actor").(*moveAnyPlayerActor)
			for _, proposer := range order {
				got := describeVerdict(move.Legal(state, proposer))
				if got != fresh[proposer] {
					t.Errorf("optIn=%v order=%v proposer=%v: shared-move verdict %q, fresh-move verdict %q", optIn, order, proposer, got, fresh[proposer])
				}
				if move.TargetPlayerIndex != boardgame.ObserverPlayerIndex {
					t.Fatalf("optIn=%v: Legal(proposer=%v) changed TargetPlayerIndex to %v", optIn, proposer, move.TargetPlayerIndex)
				}
			}
		}

		// The sentinel names nobody, so nobody may make the move as given.
		for _, proposer := range proposers {
			if fresh[proposer] == "legal" {
				t.Errorf("optIn=%v: an unset target is legal for proposer %v", optIn, proposer)
			}
		}
	}
}

// TestAnyPlayerProposeFillsTarget: proposing an unset target fills in the
// proposer before legality, so callers that never set TargetPlayerIndex
// (agents, forms) keep working.
func TestAnyPlayerProposeFillsTarget(t *testing.T) {
	for _, optIn := range []bool{false, true} {
		manager := newAnyPlayerActorManager(t, optIn)
		game, err := manager.NewDefaultGame()
		assert.For(t).ThatActual(err).IsNil()

		move := game.MoveByName("Any Player Actor").(*moveAnyPlayerActor)
		assert.For(t, optIn).ThatActual(move.TargetPlayerIndex).Equals(boardgame.ObserverPlayerIndex)
		assert.For(t, optIn).ThatActual(<-game.ProposeMove(move, 2)).IsNil()
		assert.For(t, optIn).ThatActual(move.TargetPlayerIndex).Equals(boardgame.PlayerIndex(2))

		var recorded *moveAnyPlayerActor
		for version := game.Version(); version > 0 && recorded == nil; version-- {
			applied, err := game.Move(version)
			assert.For(t, optIn).ThatActual(err).IsNil()
			recorded, _ = applied.(*moveAnyPlayerActor)
		}
		if recorded == nil {
			t.Fatalf("optIn=%v: the proposed move is not in the history", optIn)
		}
		assert.For(t, optIn).ThatActual(recorded.TargetPlayerIndex).Equals(boardgame.PlayerIndex(2))

		// Admin acts for nobody: an unset target stays unset and is refused.
		adminMove := game.MoveByName("Any Player Actor").(*moveAnyPlayerActor)
		assert.For(t, optIn).ThatActual(<-game.ProposeMove(adminMove, boardgame.AdminPlayerIndex)).IsNotNil()
		assert.For(t, optIn).ThatActual(adminMove.TargetPlayerIndex).Equals(boardgame.ObserverPlayerIndex)

		// An explicit target is never overwritten.
		other := game.MoveByName("Any Player Actor").(*moveAnyPlayerActor)
		other.TargetPlayerIndex = 1
		assert.For(t, optIn).ThatActual(<-game.ProposeMove(other, 2)).IsNotNil()
		assert.For(t, optIn).ThatActual(other.TargetPlayerIndex).Equals(boardgame.PlayerIndex(1))
	}
}
