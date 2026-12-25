package golden

import (
	"encoding/json"
	"flag"
	"testing"
	"time"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/examples/blackjack"
	"github.com/workfit/tester/assert"
)

var updateGolden = flag.Bool("update-golden", false, "update golden files if they're different instead of erroring")

func TestBasic(t *testing.T) {

	//If we also used updateGolden here, then the two tests would collide.
	err := Compare(blackjack.NewDelegate(), "test/basic_blackjack.json", false)

	assert.For(t).ThatActual(err).IsNil()

}

func TestFolder(t *testing.T) {
	err := CompareFolder(blackjack.NewDelegate(), "test", *updateGolden)
	assert.For(t).ThatActual(err).IsNil()
}

func TestStateComparisonHandlesDurableTimers(t *testing.T) {
	legacy := []byte(`{"Game":{"Count":1}}`)
	actual := []byte(`{"Game":{"Count":1},"Timers":[{"Generation":2,"Deadline":"2026-01-01T00:00:00Z","Status":"active","Move":{"Name":"Finish"}}]}`)
	if err := compareStateJSONBlobs(actual, legacy); err != nil {
		t.Fatalf("legacy state rejected durable timer metadata: %v", err)
	}

	expected := []byte(`{"Game":{"Count":1},"Timers":[{"Generation":2,"Deadline":"2027-01-01T00:00:00Z","Status":"active","Move":{"Name":"Finish"}}]}`)
	if err := compareStateJSONBlobs(actual, expected); err != nil {
		t.Fatalf("absolute timer deadline affected comparison: %v", err)
	}

	wrongIntent := []byte(`{"Game":{"Count":1},"Timers":[{"Generation":2,"Deadline":"2027-01-01T00:00:00Z","Status":"canceled","Move":{"Name":"Finish"}}]}`)
	if err := compareStateJSONBlobs(actual, wrongIntent); err == nil {
		t.Fatal("timer lifecycle mismatch was ignored")
	}
}

func TestComparisonIgnoresStoredRevisionStamp(t *testing.T) {
	unstamped := []byte(`{"Game":{"Count":1},"Players":[]}`)
	stamped := []byte(`{"Game":{"Count":1},"Players":[],"Revision":2}`)
	for _, pair := range [][2][]byte{{unstamped, stamped}, {stamped, unstamped}} {
		if err := compareStateJSONBlobs(pair[0], pair[1]); err != nil {
			t.Fatalf("states differing only in stored revision compared differently: %v", err)
		}
	}
	changed := []byte(`{"Game":{"Count":2},"Players":[],"Revision":2}`)
	if err := compareStateJSONBlobs(unstamped, changed); err == nil {
		t.Fatal("a payload difference was hidden by the stored revision stamp")
	}

	move := boardgame.MoveStorageRecord{Name: "A", Version: 1, Initiator: 1, Blob: json.RawMessage(`{"N":1}`)}
	stampedMove := move
	stampedMove.Revision = 2
	if err := compareMoveStorageRecords(move, stampedMove, false); err != nil {
		t.Fatalf("moves differing only in stored revision compared differently: %v", err)
	}
	if err := compareMoveStorageRecords(stampedMove, move, false); err != nil {
		t.Fatalf("moves differing only in stored revision compared differently: %v", err)
	}
	renamed := stampedMove
	renamed.Name = "B"
	if err := compareMoveStorageRecords(move, renamed, false); err == nil {
		t.Fatal("a renamed move was hidden by the stored revision stamp")
	}
}

func TestMoveAlignment(t *testing.T) {
	tests := []struct {
		description string
		new         []*boardgame.MoveStorageRecord
		old         []*boardgame.MoveStorageRecord
		golden      []*boardgame.MoveStorageRecord
	}{
		{
			"Single move no op",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Removed Single move",
			[]*boardgame.MoveStorageRecord{},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{},
		},
		{
			"No move with single added move",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Two move no op",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Two move simple timestamp copy",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Two move no overlap",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "C",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "D",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Two move second move blob mismatch",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{\"A\": 1}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{\"A\": 0}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{\"A\": 1}"),
				},
			},
		},
		{
			"Two move version mismatch should still work",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   3,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   3,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Two move splice at front",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(2, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Two move splice at end",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(2, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Two move singular splice in middle",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(2, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Two move double splice in middle",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "G",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(2, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(6, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "G",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(6, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Three move singular deletion in middle",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Four move double deletion in middle",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "G",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(4, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Three move singular deletion at front",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(2, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
		{
			"Three move singular deletion at end",
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(0, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(1, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "F",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(6, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
			[]*boardgame.MoveStorageRecord{
				{
					Name:      "A",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(3, 0),
					Blob:      json.RawMessage("{}"),
				},
				{
					Name:      "B",
					Version:   -1,
					Initiator: 0,
					Phase:     0,
					Proposer:  -2,
					Timestamp: time.Unix(5, 0),
					Blob:      json.RawMessage("{}"),
				},
			},
		},
	}

	for i, test := range tests {
		alignMoveTimes(test.new, test.old)
		assert.For(t, i, test.description).ThatActual(test.new).Equals(test.golden).ThenDiffOnFail()
	}
}
