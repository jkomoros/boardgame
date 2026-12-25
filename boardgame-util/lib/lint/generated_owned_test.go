package lint

import (
	"testing"

	"github.com/jkomoros/boardgame/boardgame-util/lib/codegen"
)

// TestGeneratedFileOwnedRecognisesRealReaderOutput covers the ownership check
// against what the generator really emits. The reader header wraps in the
// middle of the phrase the check used to look for, so a real auto_reader.go
// was taken for a hand-written file and lint --fix refused to refresh it.
func TestGeneratedFileOwnedRecognisesRealReaderOutput(t *testing.T) {
	reader, readerTest, err := codegen.ProcessReaders("../codegen/examplepkg")
	if err != nil {
		t.Fatalf("ProcessReaders: %v", err)
	}
	enums, err := codegen.ProcessEnums("../codegen/examplepkg")
	if err != nil {
		t.Fatalf("ProcessEnums: %v", err)
	}
	for name, contents := range map[string]string{
		"auto_reader.go":      reader,
		"auto_reader_test.go": readerTest,
		"auto_enum.go":        enums,
	} {
		if contents == "" {
			t.Fatalf("examplepkg generated no %s", name)
		}
		if !generatedFileOwned([]byte(contents)) {
			t.Errorf("a freshly generated %s is not recognised as boardgame-generated", name)
		}
	}
}
