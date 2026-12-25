package boardgame

import "testing"

// TestMoveRecordsPastTheLastVersion pins that asking for the records up to a
// version past the game's (the state under construction is one more) returns
// the game's records and no more (GO-BUGS S10): it used to slice into the
// cache's spare capacity, returning nil records, or panic past it.
func TestMoveRecordsPastTheLastVersion(t *testing.T) {
	game := testDefaultGame(t, true)

	for i := 0; i < 3; i++ {
		current := game.CurrentState().CurrentPlayerIndex()
		if err := <-game.ProposeMove(game.MoveByName("Test"), current); err != nil {
			t.Fatalf("propose move %d: %v", i, err)
		}
	}

	version := game.Version()
	if got := len(game.MoveRecords(version)); got != version {
		t.Fatalf("MoveRecords(%d) has %d records, want %d", version, got, version)
	}

	for _, upTo := range []int{version + 1, version + 100} {
		var records []*MoveStorageRecord
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("MoveRecords(%d) panicked: %v", upTo, r)
				}
			}()
			records = game.MoveRecords(upTo)
		}()
		if len(records) != version {
			t.Errorf("MoveRecords(%d) has %d records, want %d", upTo, len(records), version)
		}
		for i, record := range records {
			if record == nil {
				t.Errorf("MoveRecords(%d)[%d] is nil", upTo, i)
			}
		}
	}
}
