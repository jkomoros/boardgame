package codegen

import "bytes"

// IsGeneratedFile reports whether contents carries the header this package
// puts on everything it generates (auto_reader.go, auto_reader_test.go and
// auto_enum.go). A file without it was written by hand, whatever its name, and
// must never be replaced or removed on the generator's behalf.
//
// The reader header wraps between "generated" and "by the codegen package",
// so the match is on the part of the sentence both headers keep on one line.
func IsGeneratedFile(contents []byte) bool {
	return bytes.Contains(contents, []byte("by the codegen package via 'boardgame-util codegen'")) &&
		bytes.Contains(contents, []byte("DO NOT EDIT by hand."))
}
