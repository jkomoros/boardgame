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

// TestNoDirectivesProducesNoOutput covers issue #689: a package with the
// go:generate line but nothing annotated yet must generate nothing at all,
// not a stub that stops the package (or its tests) from building. Callers
// skip writing a file whose output is the empty string.
func TestNoDirectivesProducesNoOutput(t *testing.T) {
	readerOutput, readerTestOutput, err := ProcessReaders("testdata/nodirectives")
	if err != nil {
		t.Fatalf("ProcessReaders: %v", err)
	}
	if readerOutput != "" {
		t.Errorf("reader output for a package with no directives = %q; want none", readerOutput)
	}
	if readerTestOutput != "" {
		t.Errorf("reader test output for a package with no directives = %q; want none", readerTestOutput)
	}
	enumOutput, err := ProcessEnums("testdata/nodirectives")
	if err != nil {
		t.Fatalf("ProcessEnums: %v", err)
	}
	if enumOutput != "" {
		t.Errorf("enum output for a package with no directives = %q; want none", enumOutput)
	}
}

// TestTestFileOutputIsEmptyWithoutTestDirectives covers the generated test
// file specifically: a package whose only annotated structs are in non-test
// files (and vice versa) must get no output for the other file, rather than a
// bare header or an empty file that fails to parse at EOF.
func TestTestFileOutputIsEmptyWithoutTestDirectives(t *testing.T) {
	readerOutput, readerTestOutput, err := ProcessReaders("testdata/nestedimport")
	if err != nil {
		t.Fatalf("ProcessReaders: %v", err)
	}
	if readerOutput == "" {
		t.Fatal("testdata/nestedimport generated no reader; this test needs a package with non-test directives")
	}
	if readerTestOutput != "" {
		t.Errorf("reader test output with no annotated struct in a test file = %q; want none", readerTestOutput)
	}
}

func TestIsGeneratedFile(t *testing.T) {
	readerOutput, readerTestOutput, err := ProcessReaders("examplepkg/")
	if err != nil {
		t.Fatalf("ProcessReaders: %v", err)
	}
	enumOutput, err := ProcessEnums("examplepkg/")
	if err != nil {
		t.Fatalf("ProcessEnums: %v", err)
	}
	for name, contents := range map[string]string{
		"auto_reader.go":      readerOutput,
		"auto_reader_test.go": readerTestOutput,
		"auto_enum.go":        enumOutput,
	} {
		if contents == "" {
			t.Fatalf("examplepkg generated no %s", name)
		}
		if !IsGeneratedFile([]byte(contents)) {
			t.Errorf("IsGeneratedFile did not recognise generated %s", name)
		}
	}
	handWritten := "package examplepkg\n\n//A hand-written file that happens to be named auto_reader.go.\n"
	if IsGeneratedFile([]byte(handWritten)) {
		t.Error("IsGeneratedFile claimed a hand-written file")
	}
}
