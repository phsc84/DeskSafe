package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestTempFolderOfARunningDeskSafe: it stays although it looks old, as after the PC slept over the weekend: the
// Undo of the audio tools is in it (AU-9, SF-29).
func TestTempFolderOfARunningDeskSafe(t *testing.T) {
	root := t.TempDir()
	first, err := New(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(first.tempDir, "undo.bin")
	if err := os.WriteFile(data, []byte("old tags"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(first.tempDir, old, old); err != nil {
		t.Fatal(err)
	}
	second, err := New(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if _, err := os.Stat(data); err != nil {
		t.Errorf("the other one lost its data: %v", err)
	}
	first.Close()
	if _, err := os.Stat(first.tempDir); err == nil {
		t.Error("the folder is still there after closing")
	}
}
