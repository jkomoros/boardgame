package bolt

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/server/api/users"
)

// legacyFixtureExpectation is what github.com/boltdb/bolt v1.3.1 read back
// from the fixture database immediately after writing it. See
// testdata/README.md.
type legacyFixtureExpectation struct {
	Game       *boardgame.GameStorageRecord
	States     []json.RawMessage
	Moves      []*boardgame.MoveStorageRecord
	User       *users.StorageRecord
	Cookie     string
	AgentState string
}

// legacyFixture unpacks the checked-in database into a scratch file and
// returns its path with what it should contain.
func legacyFixture(t *testing.T) (string, *legacyFixtureExpectation) {
	t.Helper()

	encoded, err := os.ReadFile(filepath.Join("testdata", "boltdb-v1.3.1.db.gz.b64"))
	if err != nil {
		t.Fatal(err)
	}
	zipped, err := base64.StdEncoding.DecodeString(string(bytes.ReplaceAll(encoded, []byte("\n"), nil)))
	if err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(zipped))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "legacy.db")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}

	blob, err := os.ReadFile(filepath.Join("testdata", "boltdb-v1.3.1.expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expect legacyFixtureExpectation
	if err := json.Unmarshal(blob, &expect); err != nil {
		t.Fatal(err)
	}
	if expect.Game == nil || expect.Game.Version < 3 || len(expect.States) != expect.Game.Version+1 || len(expect.Moves) != expect.Game.Version {
		t.Fatalf("the expectation file does not describe a game with a few moves: %+v", expect.Game)
	}
	return path, &expect
}

func sameJSON(t *testing.T, got, want []byte) bool {
	t.Helper()
	var gotValue, wantValue interface{}
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("stored value is not JSON: %v", err)
	}
	if err := json.Unmarshal(want, &wantValue); err != nil {
		t.Fatalf("expected value is not JSON: %v", err)
	}
	return reflect.DeepEqual(gotValue, wantValue)
}

func asJSON(t *testing.T, value interface{}) []byte {
	t.Helper()
	blob, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return blob
}

// A database written by the archived github.com/boltdb/bolt v1.3.1 has to
// open, read back identically and accept further writes under
// go.etcd.io/bbolt: that is what an existing deployment's file is.
func TestReadsDatabaseWrittenByLegacyBolt(t *testing.T) {
	path, expect := legacyFixture(t)

	storage := NewStorageManager(path)
	if storage == nil {
		t.Fatal("could not open the legacy database")
	}
	id := expect.Game.ID

	game, err := storage.Game(id)
	if err != nil {
		t.Fatalf("game: %v", err)
	}
	if !sameJSON(t, asJSON(t, game), asJSON(t, expect.Game)) {
		t.Fatalf("game record = %s\nwant %s", asJSON(t, game), asJSON(t, expect.Game))
	}

	for version, want := range expect.States {
		state, err := storage.State(id, version)
		if err != nil {
			t.Fatalf("state %d: %v", version, err)
		}
		if !sameJSON(t, state, want) {
			t.Fatalf("state %d = %s\nwant %s", version, state, want)
		}
	}

	moves, err := storage.Moves(id, 0, game.Version)
	if err != nil {
		t.Fatalf("moves: %v", err)
	}
	if !sameJSON(t, asJSON(t, moves), asJSON(t, expect.Moves)) {
		t.Fatalf("moves = %s\nwant %s", asJSON(t, moves), asJSON(t, expect.Moves))
	}

	if user := storage.GetUserByCookie(expect.Cookie); user == nil || user.ID != expect.User.ID {
		t.Fatalf("user for cookie = %+v, want %+v", user, expect.User)
	}
	agentState, err := storage.AgentState(id, 1)
	if err != nil || string(agentState) != expect.AgentState {
		t.Fatalf("agent state = %q, %v; want %q", agentState, err, expect.AgentState)
	}

	//Carry the game on: one more version, written by the new library next to
	//the old pages, then read back through a second open of the same file.
	next := *game
	next.Version++
	nextState := expect.States[len(expect.States)-1]
	nextMove := *expect.Moves[len(expect.Moves)-1]
	nextMove.Version = next.Version
	if err := storage.SaveGameAndCurrentState(&next, boardgame.StateStorageRecord(nextState), &nextMove); err != nil {
		t.Fatalf("save on top of the legacy database: %v", err)
	}
	storage.Close()

	reopened := NewStorageManager(path)
	if reopened == nil {
		t.Fatal("could not reopen the database after writing to it")
	}
	defer reopened.Close()

	game, err = reopened.Game(id)
	if err != nil || game.Version != next.Version {
		t.Fatalf("game after reopen = %+v, %v; want version %d", game, err, next.Version)
	}
	moves, err = reopened.Moves(id, 0, game.Version)
	if err != nil || len(moves) != next.Version {
		t.Fatalf("moves after reopen: %d, %v; want %d", len(moves), err, next.Version)
	}
	if !sameJSON(t, asJSON(t, moves[:len(expect.Moves)]), asJSON(t, expect.Moves)) {
		t.Fatal("the legacy moves changed after a write by the new library")
	}
	for version, want := range expect.States {
		state, err := reopened.State(id, version)
		if err != nil || !sameJSON(t, state, want) {
			t.Fatalf("legacy state %d changed after a write by the new library (%v)", version, err)
		}
	}
}
