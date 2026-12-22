package glb

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUpToDateNoticesAnEditedTexture(t *testing.T) {
	dir := t.TempDir()
	source, out := filepath.Join(dir, "skin.dds"), filepath.Join(dir, "skin.png")
	now := time.Now()
	touch := func(path string, at time.Time) {
		t.Helper()
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	touch(source, now)
	if upToDate(out, source) {
		t.Fatal("a missing conversion counted as up to date")
	}
	touch(out, now.Add(time.Second))
	if !upToDate(out, source) {
		t.Fatal("a newer conversion was not reused")
	}
	touch(source, now.Add(time.Minute))
	if upToDate(out, source) {
		t.Fatal("an edited texture kept its stale conversion")
	}
}
