package boardgame

import (
	"strings"
	"testing"
)

// TestSetUpWithUnknownAgentPersistsNothing covers a game set up with an agent
// name the manager doesn't know. The name used to be looked up only after
// version 0 was saved, so the failed set-up left an orphan game in storage
// (which has no delete) for ListGames to show.
func TestSetUpWithUnknownAgentPersistsNothing(t *testing.T) {
	storage := newTestStorageManager()
	manager, err := NewGameManager(defaultTestGameDelegate(0), storage)
	if err != nil {
		t.Fatalf("NewGameManager: %v", err)
	}
	if manager.AgentByName("test") == nil {
		t.Fatal("the test manager has no agent named test; the control below would prove nothing")
	}

	game, err := manager.NewGame(0, nil, []string{"", "test", "no-such-agent"})
	if err == nil {
		t.Fatal("NewGame with an unknown agent name succeeded")
	}
	if !strings.Contains(err.Error(), "no-such-agent") {
		t.Fatalf("NewGame error = %v; want it to name the unknown agent", err)
	}
	if game != nil {
		t.Fatalf("NewGame returned game %v alongside an error", game.ID())
	}
	if len(storage.games) != 0 {
		t.Fatalf("storage holds %d game record(s) after a failed set-up; want none\n%v", len(storage.games), storage)
	}
	if len(storage.states) != 0 {
		t.Fatalf("storage holds states for %d game(s) after a failed set-up; want none\n%v", len(storage.states), storage)
	}
	if len(storage.moves) != 0 {
		t.Fatalf("storage holds moves for %d game(s) after a failed set-up; want none", len(storage.moves))
	}

	//Control: the same call with only known agents does persist a game, so
	//the assertions above are able to fail.
	game, err = manager.NewGame(0, nil, []string{"", "test", ""})
	if err != nil {
		t.Fatalf("NewGame with a known agent: %v", err)
	}
	if _, ok := storage.games[game.ID()]; !ok || len(storage.games) != 1 {
		t.Fatalf("storage holds %d game record(s) after a successful set-up; want exactly the new game", len(storage.games))
	}
}
