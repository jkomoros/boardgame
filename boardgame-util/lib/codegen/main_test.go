package codegen

import (
	"log"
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

// writeFileAtomically replaces path via a rename so that packages compiled
// concurrently by `go test ./...` (examplepkg itself) never observe a
// truncated, partially written file.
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

func TestBuild(t *testing.T) {

	log.Println("WARNING: running this command generates auto output for examplepkg/")

	//Get default options

	output, testOutput, err := ProcessReaders("examplepkg/")

	assert.For(t).ThatActual(err).IsNil()

	enumOutput, err := ProcessEnums("examplepkg/")

	assert.For(t).ThatActual(err).IsNil()

	err = writeFileAtomically("examplepkg/auto_reader.go", []byte(output), 0o644)
	assert.For(t).ThatActual(err).IsNil()

	err = writeFileAtomically("examplepkg/auto_reader_test.go", []byte(testOutput), 0o644)
	assert.For(t).ThatActual(err).IsNil()

	err = writeFileAtomically("examplepkg/auto_enum.go", []byte(enumOutput), 0o644)
	assert.For(t).ThatActual(err).IsNil()

	cmd := exec.Command("go", "test")
	cmd.Dir = "./examplepkg/"

	err = cmd.Run()

	if !assert.For(t).ThatActual(err).IsNil().Passed() {
		log.Println(err)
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
