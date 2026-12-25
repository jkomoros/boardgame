package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const codegenTestAnnotatedSource = `package game

//boardgame:codegen
type gameState struct {
	Count int
}

//boardgame:codegen
const (
	colorUnknown = iota
	colorRed
	colorBlue
)
`

const codegenTestAnnotatedTestSource = `package game

//boardgame:codegen
type testOnlyState struct {
	Count int
}
`

const codegenTestBareSource = `package game

type gameState struct {
	Count int
}

const (
	colorUnknown = iota
	colorRed
	colorBlue
)
`

const codegenTestBareTestSource = `package game

type testOnlyState struct {
	Count int
}
`

var codegenTestGeneratedFiles = []string{"auto_reader.go", "auto_reader_test.go", "auto_enum.go"}

func writeCodegenTestPackage(t *testing.T, dir, source, testSource string) {
	t.Helper()
	for name, contents := range map[string]string{"main.go": source, "main_test.go": testSource} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func runCodegenTestAll(t *testing.T, dir string) {
	t.Helper()
	if err := generateReaders(dir, "auto_reader.go", "auto_reader_test.go"); err != nil {
		t.Fatalf("generateReaders: %v", err)
	}
	if err := generateEnums(dir, "auto_enum.go"); err != nil {
		t.Fatalf("generateEnums: %v", err)
	}
}

func codegenTestFileExists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	if err == nil {
		return true
	}
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	t.Fatal(err)
	return false
}

// TestCodegenWritesNothingWithoutDirectives covers issue #689: running
// codegen on a package with nothing annotated must not create any generated
// file, in particular not an empty or header-only one that breaks the build.
func TestCodegenWritesNothingWithoutDirectives(t *testing.T) {
	dir := t.TempDir()
	writeCodegenTestPackage(t, dir, codegenTestBareSource, codegenTestBareTestSource)

	runCodegenTestAll(t, dir)

	for _, name := range codegenTestGeneratedFiles {
		if codegenTestFileExists(t, filepath.Join(dir, name)) {
			t.Errorf("codegen created %s for a package with no directives", name)
		}
	}
}

// TestCodegenRemovesStaleGeneratedFiles covers regenerating after the last
// directive is removed: the files the earlier run generated used to be left
// behind, still compiling methods for structs that no longer ask for them.
func TestCodegenRemovesStaleGeneratedFiles(t *testing.T) {
	dir := t.TempDir()
	writeCodegenTestPackage(t, dir, codegenTestAnnotatedSource, codegenTestAnnotatedTestSource)

	runCodegenTestAll(t, dir)

	for _, name := range codegenTestGeneratedFiles {
		contents, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("codegen did not create %s for an annotated package: %v", name, err)
		}
		if len(contents) == 0 {
			t.Fatalf("codegen created an empty %s", name)
		}
	}

	writeCodegenTestPackage(t, dir, codegenTestBareSource, codegenTestBareTestSource)

	runCodegenTestAll(t, dir)

	for _, name := range codegenTestGeneratedFiles {
		if codegenTestFileExists(t, filepath.Join(dir, name)) {
			t.Errorf("codegen left a stale %s behind after the last directive was removed", name)
		}
	}
}

// TestCodegenNeverRemovesHandWrittenFiles covers the guard on that removal:
// a file with a generated file's name but without the generator's header was
// written by hand, and must survive a run that generates nothing.
func TestCodegenNeverRemovesHandWrittenFiles(t *testing.T) {
	dir := t.TempDir()
	writeCodegenTestPackage(t, dir, codegenTestBareSource, codegenTestBareTestSource)

	handWritten := map[string]string{
		"auto_reader.go":      "package game\n\n//Written by hand.\nfunc handWrittenReader() {}\n",
		"auto_reader_test.go": "package game\n\n//Written by hand.\nfunc handWrittenReaderTest() {}\n",
		"auto_enum.go":        "package game\n\n//Written by hand.\nfunc handWrittenEnum() {}\n",
	}
	for name, contents := range handWritten {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	runCodegenTestAll(t, dir)

	for name, want := range handWritten {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Errorf("codegen removed hand-written %s: %v", name, err)
			continue
		}
		if string(got) != want {
			t.Errorf("codegen changed hand-written %s to %q", name, got)
		}
	}
}

// TestCodegenNoTestLeavesTestFileAlone covers --no-test, which passes no test
// file name: the generated test file is then neither written nor removed.
func TestCodegenNoTestLeavesTestFileAlone(t *testing.T) {
	dir := t.TempDir()
	writeCodegenTestPackage(t, dir, codegenTestAnnotatedSource, codegenTestAnnotatedTestSource)
	runCodegenTestAll(t, dir)
	writeCodegenTestPackage(t, dir, codegenTestBareSource, codegenTestBareTestSource)

	if err := generateReaders(dir, "auto_reader.go", ""); err != nil {
		t.Fatalf("generateReaders: %v", err)
	}

	if codegenTestFileExists(t, filepath.Join(dir, "auto_reader.go")) {
		t.Error("codegen left a stale auto_reader.go behind")
	}
	if !codegenTestFileExists(t, filepath.Join(dir, "auto_reader_test.go")) {
		t.Error("codegen removed auto_reader_test.go although it was told not to manage the test file")
	}
}
