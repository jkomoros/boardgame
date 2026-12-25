package mysql

import (
	"github.com/golang-migrate/migrate/v4"
	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/server/api/extendedgame"
	"github.com/jkomoros/boardgame/storage/internal/test"
	"github.com/jkomoros/boardgame/storage/mysql/connect"
	"github.com/workfit/tester/assert"
	"log"
	"net"
	"os"
	"testing"
	"time"

	"github.com/jkomoros/boardgame/server/api/tablelease"
)

func TestRematchMetadataConversionRoundTrip(t *testing.T) {
	want := &extendedgame.StorageRecord{
		Open: true, Visible: true, Owner: "owner", CompanionRoomCode: "PLAY",
		CompanionLocked: true, RematchGameID: "0123456789abcdef", RematchReady: true,
	}
	got := newExtendedGameStorageRecord(want).ToStorageRecord()
	if *got != *want {
		t.Fatalf("extended rematch round trip = %+v; want %+v", got, want)
	}

	combined := &extendedgame.CombinedStorageRecord{StorageRecord: *want}
	combinedGot := newCombinedGameStorageRecord(combined).ToStorageRecord()
	if combinedGot.RematchGameID != want.RematchGameID || !combinedGot.RematchReady {
		t.Fatalf("combined rematch round trip = %+v", combinedGot.StorageRecord)
	}
}

const (
	testDSN          = "root:root@tcp(localhost:3306)/TEMPORARY_DATABASE_boardgame_test"
	pathToMigrations = "$GOPATH/src/github.com/jkomoros/boardgame/storage/mysql/migrations/"
)

func TestTableLeaseTransferSchemaCompatibilityBoundary(t *testing.T) {
	if tableLeaseUsesTransferColumns(&tablelease.StorageRecord{}) {
		t.Fatal("ordinary lease unexpectedly requires migration 0023")
	}
	for _, record := range []*tablelease.StorageRecord{
		{TransferID: "x"}, {PreviousDeviceID: "x"}, {TransitionKind: tablelease.TransitionHostAction},
	} {
		if !tableLeaseUsesTransferColumns(record) {
			t.Fatalf("transfer-capable record did not require migration 0023: %+v", record)
		}
	}
}

func TestTableLeaseTransferMigrationRoundTrip(t *testing.T) {
	if _, err := net.DialTimeout("tcp", "localhost:3306", 200*time.Millisecond); err != nil {
		t.Skip("MySQL not available at localhost:3306")
	}
	db, err := connect.Db(testDSN, true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migrations, err := connect.Migrations(db)
	if err != nil {
		t.Fatal(err)
	}
	defer migrations.Close()
	if err := migrations.Up(); err != nil && err != migrate.ErrNoChange {
		t.Fatal(err)
	}
	manager := &StorageManager{db: db}
	defer func() {
		if err := migrations.Up(); err != nil && err != migrate.ErrNoChange {
			t.Errorf("restore latest migration: %v", err)
		}
	}()
	// Target 0023 by number: stepping down one from the latest migration
	// stopped reaching it when 0024 landed.
	if err := migrations.Migrate(22); err != nil {
		t.Fatal(err)
	}
	available, err := manager.companionTableTransferColumnsAvailable()
	if err != nil || available {
		t.Fatalf("0023 down availability/error = %t/%v", available, err)
	}
	if err := migrations.Migrate(23); err != nil {
		t.Fatal(err)
	}
	available, err = manager.companionTableTransferColumnsAvailable()
	if err != nil || !available {
		t.Fatalf("0023 up availability/error = %t/%v", available, err)
	}
}

// TestMoveRevisionMigrationCompatibility runs the moves compatibility code
// against a real database on both sides of migration 0026: without the
// Revision column (0025) moves save and read as stored revision 0 and a
// non-zero revision is refused; with it (0026) the revision round-trips; and
// the down migration returns to the first behavior.
func TestMoveRevisionMigrationCompatibility(t *testing.T) {
	if _, err := net.DialTimeout("tcp", "localhost:3306", 200*time.Millisecond); err != nil {
		t.Skip("MySQL not available at localhost:3306")
	}
	db, err := connect.Db(testDSN, true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migrations, err := connect.Migrations(db)
	if err != nil {
		t.Fatal(err)
	}
	defer migrations.Close()
	if err := migrations.Migrate(25); err != nil && err != migrate.ErrNoChange {
		t.Fatal(err)
	}

	connectStorage := func() *StorageManager {
		t.Helper()
		storage := NewStorageManager(true)
		if err := storage.Connect(testDSN); err != nil {
			t.Fatal(err)
		}
		return storage
	}
	storage := connectStorage()
	defer func() {
		storage.Close()
		cleanup := connectStorage()
		cleanup.CleanUp()
		cleanup.Close()
	}()

	created := time.Now().Truncate(time.Second)
	head := &boardgame.GameStorageRecord{
		Name: "storedrevisiontest", ID: "0123456789abcdef", SecretSalt: "salt",
		Created: created, Modified: created, NumPlayers: 2, Agents: []string{"", ""},
	}
	if err := storage.SaveGameAndCurrentState(head, boardgame.StateStorageRecord(`{}`), nil); err != nil {
		t.Fatal(err)
	}
	save := func(storage *StorageManager, revision int) error {
		t.Helper()
		next := *head
		next.Version++
		move := &boardgame.MoveStorageRecord{
			Name: "Stored Revision Test", Version: next.Version, Initiator: next.Version,
			Phase: 2, Proposer: 1, Timestamp: created.Add(time.Duration(next.Version) * time.Second),
			Blob: []byte(`{"A":1}`), Revision: revision,
		}
		if err := storage.SaveGameAndCurrentState(&next, boardgame.StateStorageRecord(`{}`), move); err != nil {
			return err
		}
		head = &next
		return nil
	}
	// requireMoves checks every stored move, through Move and through Moves.
	requireMoves := func(storage *StorageManager, wantRevisions ...int) {
		t.Helper()
		moves, err := storage.Moves(head.ID, 0, len(wantRevisions))
		if err != nil {
			t.Fatal(err)
		}
		if len(moves) != len(wantRevisions) {
			t.Fatalf("Moves returned %d records; want %d", len(moves), len(wantRevisions))
		}
		for i, want := range wantRevisions {
			version := i + 1
			move, err := storage.Move(head.ID, version)
			if err != nil {
				t.Fatal(err)
			}
			for _, got := range []*boardgame.MoveStorageRecord{move, moves[i]} {
				if got.Revision != want {
					t.Errorf("move %d has stored revision %d; want %d", version, got.Revision, want)
				}
				if got.Name != "Stored Revision Test" || got.Version != version || got.Initiator != version ||
					got.Phase != 2 || got.Proposer != 1 || string(got.Blob) != `{"A":1}` ||
					!got.Timestamp.Equal(created.Add(time.Duration(version)*time.Second)) {
					t.Errorf("move %d did not round-trip: %+v", version, got)
				}
			}
		}
	}
	requireColumn := func(storage *StorageManager, want bool) {
		t.Helper()
		available, err := storage.moveRevisionColumnAvailable()
		if err != nil || available != want {
			t.Fatalf("moves.Revision availability/error = %t/%v; want %t", available, err, want)
		}
	}

	// At 0025 there is no Revision column.
	requireColumn(storage, false)
	if err := save(storage, 0); err != nil {
		t.Fatal("couldn't save a move before migration 0026: ", err)
	}
	requireMoves(storage, 0)
	if err := save(storage, 3); err == nil {
		t.Fatal("a move with a stored revision was saved without a column to hold it")
	}
	stored, err := storage.Game(head.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Version != 1 {
		t.Fatalf("refused move save left the game at version %d; want 1", stored.Version)
	}
	requireMoves(storage, 0)

	// Up to 0026: the same live storage manager picks the column up.
	if err := migrations.Migrate(26); err != nil {
		t.Fatal(err)
	}
	requireColumn(storage, true)
	if err := save(storage, 3); err != nil {
		t.Fatal("couldn't save a move with a stored revision after migration 0026: ", err)
	}
	if err := save(storage, 0); err != nil {
		t.Fatal(err)
	}
	requireMoves(storage, 0, 3, 0)

	// Down to 0025 again. A binary that has seen the column keeps selecting
	// it, so (as the README says) only a fresh one may run against it.
	if err := migrations.Migrate(25); err != nil {
		t.Fatal(err)
	}
	storage.Close()
	storage = connectStorage()
	requireColumn(storage, false)
	requireMoves(storage, 0, 0, 0)
	if err := save(storage, 0); err != nil {
		t.Fatal("couldn't save a move after the 0026 down migration: ", err)
	}
	requireMoves(storage, 0, 0, 0, 0)

	if err := migrations.Up(); err != nil && err != migrate.ErrNoChange {
		t.Fatal(err)
	}
	requireMoves(storage, 0, 0, 0, 0)
}

// If outputTables is true, then will print create_tables.sql
const outputTables = false

func TestOutputTables(t *testing.T) {
	if !outputTables {
		return
	}

	filename := "create_tables.sql"

	log.Println("Outputing tables to", filename)

	if _, err := os.Stat(filename); err == nil {
		log.Println("That file already exists. Quitting. Delete it if you want to create a new one.")
		return
	}

	f, err := os.Create(filename)

	if err != nil {
		log.Println("Couldn't open file:", err)
	}

	defer f.Close()

	manager := NewStorageManager(true)
	manager.Connect("root:root@tcp(localhost:3306)/boardgame_test")

	logger := log.New(f, "", 0x0)

	manager.dbMap.TraceOn("", logger)

	manager.dbMap.CreateTablesIfNotExists()

}

func GetTestDatabase(t *testing.T) *StorageManager {

	db, err := connect.Db(testDSN, true, true)

	if err != nil {
		t.Fatal("Couldn't get db: " + err.Error())
		return nil
	}

	m, err := connect.Migrations(db)

	if err != nil {
		t.Fatal("Couldn't get migrations: " + err.Error())
		return nil
	}

	if err := m.Up(); err != nil {
		if err != migrate.ErrNoChange {
			t.Fatal("Couldn't upgrade test database: ", err.Error())
			return nil
		}
	}

	m.Close()

	return NewStorageManager(true)

}

func TestStorageManager(t *testing.T) {
	conn, err := net.DialTimeout("tcp", "localhost:3306", 250*time.Millisecond)
	if err != nil {
		t.Skip("MySQL integration test requires a server on localhost:3306")
	}
	conn.Close()

	test.Test(func() test.StorageManager {
		return GetTestDatabase(t)
	}, "mysql", testDSN, t)
	test.SequentialGameVersionTest(func() test.StorageManager {
		return GetTestDatabase(t)
	}, testDSN, t)

}

func TestWinnersConversion(t *testing.T) {
	tests := []struct {
		input       string
		result      []boardgame.PlayerIndex
		expectError bool
	}{
		{
			"",
			nil,
			false,
		},
		{
			"1,2",
			[]boardgame.PlayerIndex{1, 2},
			false,
		},
		{
			"-1",
			[]boardgame.PlayerIndex{-1},
			false,
		},
		{
			"1,2,",
			nil,
			true,
		},
	}

	for i, test := range tests {
		winners, err := stringToWinners(test.input)

		if test.expectError {
			assert.For(t, i).ThatActual(err).IsNotNil()
			continue
		} else {
			assert.For(t, i).ThatActual(err).IsNil()
		}

		assert.For(t, i).ThatActual(winners).Equals(test.result).ThenDiffOnFail()

		reInput := winnersToString(test.result)

		assert.For(t, i).ThatActual(reInput).Equals(test.input)
	}
}
