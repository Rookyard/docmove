package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewedApplyRecoversAfterLateRenameFailure(t *testing.T) {
	for _, concurrent := range []bool{false, true} {
		name := "restores published files"
		if concurrent {
			name = "preserves concurrent changes"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			first := put(t, dir, "first.md", "Original first.")
			second := put(t, dir, "second.md", "Original second.")
			newPath := filepath.Join(dir, "new.md")
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			before := map[string][]byte{"first.md": []byte("Original first."), "second.md": []byte("Original second.")}
			after := map[string][]byte{"first.md": []byte("Updated first."), "second.md": []byte("Updated second."), "new.md": []byte("New content.")}
			lateErr := errors.New("simulated late rename failure")
			rename := func(from, to string) error {
				if to != "second.md" {
					return root.Rename(from, to)
				}
				assertFile(t, first, "Updated first.")
				assertFile(t, newPath, "New content.")
				if concurrent {
					if err := os.WriteFile(first, []byte("Concurrent existing edit."), 0644); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(newPath, []byte("Concurrent new-file edit."), 0644); err != nil {
						t.Fatal(err)
					}
				}
				return lateErr
			}
			err = applyReviewedWithRename(root, before, after, []string{"first.md", "new.md", "second.md"}, map[string]string{"new.md": "first.md"}, rename)
			if !errors.Is(err, lateErr) {
				t.Fatalf("expected apply error, got %v", err)
			}
			if concurrent {
				if !strings.Contains(err.Error(), "recovery incomplete") || !strings.Contains(err.Error(), "first.md") || !strings.Contains(err.Error(), "new.md") {
					t.Fatalf("expected both conflicts to be reported, got %v", err)
				}
				assertFile(t, first, "Concurrent existing edit.")
				assertFile(t, newPath, "Concurrent new-file edit.")
			} else {
				if !strings.Contains(err.Error(), "rolled back published file changes") {
					t.Fatalf("expected successful file recovery, got %v", err)
				}
				assertFile(t, first, "Original first.")
				assertRefactorAbsent(t, dir, "new.md")
			}
			assertFile(t, second, "Original second.")
			temps, err := filepath.Glob(filepath.Join(dir, ".docmove-*"))
			if err != nil || len(temps) != 0 {
				t.Fatalf("left staging files %v: %v", temps, err)
			}
		})
	}
}
