package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/jkomoros/boardgame/boardgame-util/internal/fileutil"
	codegenPkg "github.com/jkomoros/boardgame/boardgame-util/lib/codegen"
)

// publishCodegenOutputs brings the generated files in dir in line with
// outputs, which maps each generated file's name to its contents, as one
// transaction.
//
// Empty contents mean the package has nothing annotated for that file, so no
// file is written: a stub would not build. If an earlier run left one behind
// (the last directive has since been removed) it is now stale and would keep
// compiling methods for structs that no longer ask for them, so it is removed,
// but only if it carries the generator's own header. A hand-written file that
// merely has a generated file's name is never deleted.
func publishCodegenOutputs(dir string, outputs map[string]string) error {
	specs := make(map[string]fileutil.FileSpec, len(outputs))
	for name, contents := range outputs {
		if contents != "" {
			specs[name] = fileutil.FileSpec{Contents: []byte(contents), Mode: 0o644}
			continue
		}
		existing, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if codegenPkg.IsGeneratedFile(existing) {
			specs[name] = fileutil.FileSpec{Delete: true}
		}
	}
	if len(specs) == 0 {
		return nil
	}
	return fileutil.WriteFileSetAtomic(dir, specs, true)
}

// generateReaders runs reader codegen for the package in dir and publishes
// the result. testFile is "" to leave the generated test file alone.
func generateReaders(dir, outputFile, testFile string) error {
	readerOutput, testReaderOutput, err := codegenPkg.ProcessReaders(dir)
	if err != nil {
		return errors.New("Couldn't process readers: " + err.Error())
	}
	outputs := map[string]string{outputFile: readerOutput}
	if testFile != "" {
		outputs[testFile] = testReaderOutput
	}
	if err := publishCodegenOutputs(dir, outputs); err != nil {
		return errors.New("Couldn't publish generated reader files: " + err.Error())
	}
	return nil
}

// generateEnums runs enum codegen for the package in dir and publishes the
// result.
func generateEnums(dir, outputFile string) error {
	enumOutput, err := codegenPkg.ProcessEnums(dir)
	if err != nil {
		return errors.New("Couldn't process enums: " + err.Error())
	}
	if err := publishCodegenOutputs(dir, map[string]string{outputFile: enumOutput}); err != nil {
		return errors.New("Couldn't output file: " + err.Error())
	}
	return nil
}
