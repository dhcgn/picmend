package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestGlossary fails if the generated file is out of date or a reference is
// broken. It is for projects that already run go test ./...; all others run the
// tool with check.
func TestGlossary(t *testing.T) {
	if _, err := run(".", []string{"check"}); err != nil {
		t.Fatal(err)
	}

	// Go repeats an old result while the files that a test opened are the same.
	// Opening the folders too makes it notice new files.
	g, err := load(".")
	if err != nil {
		t.Fatal(err)
	}
	files, err := g.files()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, file := range files {
		for dir := filepath.Dir(file); !seen[dir]; dir = filepath.Dir(dir) {
			seen[dir] = true
			if f, err := os.Open(filepath.Join(g.root, dir)); err == nil {
				f.Close()
			}
		}
	}
}
