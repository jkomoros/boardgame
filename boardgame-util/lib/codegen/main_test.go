package codegen

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/workfit/tester/assert"
)

func TestOutput(t *testing.T) {

	readerOutput, _, err := ProcessReaders("examplepkg/")

	assert.For(t).ThatActual(err).IsNil()

	expectedBytes, err := os.ReadFile("test/expected_auto_reader.txt")

	assert.For(t).ThatActual(err).IsNil()

	assert.For(t).ThatActual(strings.TrimSpace(readerOutput)).Equals(strings.TrimSpace(string(expectedBytes))).ThenDiffOnFail()

}

func TestOutputTest(t *testing.T) {

	_, readerTestOutput, err := ProcessReaders("examplepkg/")

	assert.For(t).ThatActual(err).IsNil()

	expectedBytes, err := os.ReadFile("test/expected_auto_reader_test.txt")

	assert.For(t).ThatActual(err).IsNil()

	assert.For(t).ThatActual(strings.TrimSpace(readerTestOutput)).Equals(strings.TrimSpace(string(expectedBytes))).ThenDiffOnFail()

}

func TestReaderRecursivelyFlattensImportedMoveBases(t *testing.T) {
	readerOutput, _, err := ProcessReaders("testdata/nestedimport")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"TargetPlayerIndex": boardgame.TypePlayerIndex`,
		`"Choice":`,
		`boardgame.TypeInt`,
	} {
		if !strings.Contains(readerOutput, want) {
			t.Fatalf("generated nested imported reader omitted %s:\n%s", want, readerOutput)
		}
	}
}

func TestEnumOutput(t *testing.T) {

	enumOutput, err := ProcessEnums("examplepkg/")
	assert.For(t).ThatActual(err).IsNil()

	expectedBytes, err := os.ReadFile("test/expected_auto_enum.txt")

	assert.For(t).ThatActual(err).IsNil()

	trimmedOut := strings.TrimSpace(enumOutput)
	trimmedExpected := strings.TrimSpace(string(expectedBytes))

	assert.For(t).ThatActual(trimmedOut).Equals(trimmedExpected).ThenDiffOnFail()

}

// writeFileAtomically replaces path via a rename so that, even under
// -update-generated, packages compiled concurrently by `go test ./...`
// (examplepkg itself) never observe a truncated, partially written file.
func writeFileAtomically(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

var updateGenerated = flag.Bool("update-generated", false, "rewrite examplepkg's checked-in auto_*.go files when they differ from codegen's output, instead of failing")

// TestBuild checks that examplepkg's checked-in generated files match what
// codegen produces now, and that they compile and pass their own tests.
//
// It used to rewrite those tracked files on every run, which raced with
// `go test ./...` compiling examplepkg concurrently. Now it only reads them;
// pass -update-generated to regenerate them after a codegen change.
func TestBuild(t *testing.T) {

	output, testOutput, err := ProcessReaders("examplepkg/")
	if err != nil {
		t.Fatalf("ProcessReaders: %v", err)
	}

	enumOutput, err := ProcessEnums("examplepkg/")
	if err != nil {
		t.Fatalf("ProcessEnums: %v", err)
	}

	generated := []struct {
		path     string
		contents string
	}{
		{"examplepkg/auto_reader.go", output},
		{"examplepkg/auto_reader_test.go", testOutput},
		{"examplepkg/auto_enum.go", enumOutput},
	}

	for _, file := range generated {
		current, err := os.ReadFile(file.path)
		if err == nil && string(current) == file.contents {
			continue
		}
		if !*updateGenerated {
			problem := "does not match codegen's output"
			if err != nil {
				problem = err.Error()
			}
			t.Errorf("%s: %s; run `go test ./boardgame-util/lib/codegen -run TestBuild -update-generated` and commit the result", file.path, problem)
			continue
		}
		if err := writeFileAtomically(file.path, []byte(file.contents), 0o644); err != nil {
			t.Fatalf("update %s: %v", file.path, err)
		}
	}
	if t.Failed() {
		return
	}

	cmd := exec.Command("go", "test")
	cmd.Dir = "./examplepkg/"

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("go test in examplepkg: %v\n%s", err, out)
	}

}

func TestOverrideDisplayNames(t *testing.T) {

	tests := []struct {
		input       string
		hasOverride bool
		displayName string
	}{
		{
			`display:"bam"`,
			true,
			"bam",
		},
		{
			" display:\"foo\"\n",
			true,
			"foo",
		},
		{
			`display:"hello \"john\""`,
			true,
			`hello \"john\"`,
		},
		{
			"blarg\n",
			false,
			"",
		},
		{
			`display:""`,
			true,
			"",
		},
	}

	for i, test := range tests {
		hasOverride, displayName := overrideDisplayname(test.input)

		assert.For(t, i).ThatActual(hasOverride).Equals(test.hasOverride)
		assert.For(t, i).ThatActual(displayName).Equals(test.displayName)

	}

}
