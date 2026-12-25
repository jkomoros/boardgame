# Legacy bolt fixture

`boltdb-v1.3.1.db.gz.b64` is a database file written by the archived
`github.com/boltdb/bolt` v1.3.1, the library this package used before it moved
to `go.etcd.io/bbolt`. `TestReadsDatabaseWrittenByLegacyBolt` opens it with the
current library to prove that an existing deployment's file still reads back
identically and accepts new writes.

It holds one tictactoe game with eight moves (four placed tokens and their
fix-ups), one user with a cookie, and one agent state.
`boltdb-v1.3.1.expected.json` is what the old library itself read back from
the file right after writing it.

The file is gzipped and base64-encoded, not stored raw, for two reasons: the
raw file is 256 KB of mostly empty 16 KB pages (it was written on darwin/arm64;
bolt reads the page size from the file, so Linux's 4 KB pages open it too), and
`TestNoBuildArtifactsAreTracked` at the repository root rejects any tracked
file that starts like a bolt database, because stray ones from local serves
used to get committed. This one is deliberate and cannot be mistaken for one.

## Regenerating

It cannot be regenerated from this tree: the old library is no longer a
dependency, and it should not need to be, since the point is that the bytes
are old. It was produced once, at the commit before the import changed, by a
throwaway test in this package that:

1. opened `NewStorageManager` on a scratch path;
2. created a `tictactoe` game through a `boardgame.GameManager` on that
   storage and proposed `Place Token` at slots 4, 0, 8 and 2;
3. called `UpdateUser`, `ConnectCookieToUser` and `SaveAgentState`;
4. read `Game`, every `State`, `Moves` and the user back into the JSON file;
5. closed the database and wrote `base64(gzip(file))`, wrapped at 76 columns.
