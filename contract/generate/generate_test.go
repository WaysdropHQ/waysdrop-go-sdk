package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The files in courier/ must be what the contract gives.
func TestGeneratedFilesAreUpToDate(t *testing.T) {
	files, err := generate("../courier")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 {
		t.Fatalf("made %d files", len(files))
	}
	for name, want := range files {
		have, err := os.ReadFile(filepath.Join("../../courier", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(have, want) {
			t.Errorf("courier/%s is out of date: run `go run ./contract/generate`", name)
		}
	}
}
