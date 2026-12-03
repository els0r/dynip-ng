package update

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/els0r/dynip-ng/pkg/cfg"
)

func writeTestFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("failed to write %s: %s", path, err)
	}
	// WriteFile only applies mode on creation and is subject to umask
	if err := os.Chmod(path, mode); err != nil {
		t.Fatalf("failed to chmod %s: %s", path, err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %s", path, err)
	}
	return string(b)
}

func newTestFileUpdate(t *testing.T, template, output string) *FileUpdate {
	t.Helper()
	fu, err := NewFileUpdate(&cfg.FileConfig{Template: template, Output: output})
	if err != nil {
		t.Fatalf("failed to create file updater: %s", err)
	}
	return fu
}

func TestFileUpdate(t *testing.T) {
	dir := t.TempDir()
	tmpl := filepath.Join(dir, "site.gotmpl")
	writeTestFile(t, tmpl, "bind {{ . }}\n", 0o644)

	t.Run("creates new output with default mode", func(t *testing.T) {
		out := filepath.Join(dir, "new-site")
		if err := newTestFileUpdate(t, tmpl, out).Update(context.Background(), "84.12.1.1"); err != nil {
			t.Fatalf("update failed: %s", err)
		}
		if got := readTestFile(t, out); got != "bind 84.12.1.1\n" {
			t.Fatalf("unexpected output %q", got)
		}
		fi, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != defaultOutputMode {
			t.Fatalf("got mode %o, want %o", fi.Mode().Perm(), defaultOutputMode)
		}
	})

	t.Run("keeps mode of existing output", func(t *testing.T) {
		out := filepath.Join(dir, "existing-site")
		writeTestFile(t, out, "old\n", 0o640)

		if err := newTestFileUpdate(t, tmpl, out).Update(context.Background(), "84.12.1.2"); err != nil {
			t.Fatalf("update failed: %s", err)
		}
		if got := readTestFile(t, out); got != "bind 84.12.1.2\n" {
			t.Fatalf("unexpected output %q", got)
		}
		fi, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o640 {
			t.Fatalf("got mode %o, want 640", fi.Mode().Perm())
		}
	})

	t.Run("failing template leaves output intact", func(t *testing.T) {
		badTmpl := filepath.Join(dir, "bad.gotmpl")
		// accessing a field on a string fails at execution time, not at parse time
		writeTestFile(t, badTmpl, "bind {{ .Missing }}\n", 0o644)
		out := filepath.Join(dir, "untouched-site")
		writeTestFile(t, out, "old\n", 0o644)

		if err := newTestFileUpdate(t, badTmpl, out).Update(context.Background(), "84.12.1.3"); err == nil {
			t.Fatal("expected template execution error")
		}
		if got := readTestFile(t, out); got != "old\n" {
			t.Fatalf("output was modified: %q", got)
		}
	})

	t.Run("symlinked output replaces target and keeps link", func(t *testing.T) {
		target := filepath.Join(dir, "real-site")
		writeTestFile(t, target, "old\n", 0o644)
		link := filepath.Join(dir, "linked-site")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}

		if err := newTestFileUpdate(t, tmpl, link).Update(context.Background(), "84.12.1.4"); err != nil {
			t.Fatalf("update failed: %s", err)
		}
		fi, err := os.Lstat(link)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode()&os.ModeSymlink == 0 {
			t.Fatal("symlink was replaced by a regular file")
		}
		if got := readTestFile(t, target); got != "bind 84.12.1.4\n" {
			t.Fatalf("unexpected target content %q", got)
		}
	})

	t.Run("no temporary files left behind", func(t *testing.T) {
		matches, err := filepath.Glob(filepath.Join(dir, ".*.tmp-*"))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Fatalf("leftover temporary files: %v", matches)
		}
	})
}

func TestFileUpdateFallsBackInPlace(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("directory permissions are not enforced for root")
	}
	dir := t.TempDir()
	tmpl := filepath.Join(dir, "site.gotmpl")
	writeTestFile(t, tmpl, "bind {{ . }}\n", 0o644)

	outDir := filepath.Join(dir, "readonly")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(outDir, "site")
	writeTestFile(t, out, "old\n", 0o644)

	// file stays writable, directory does not: no temp file can be created next to it
	if err := os.Chmod(outDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(outDir, 0o755) })

	if err := newTestFileUpdate(t, tmpl, out).Update(context.Background(), "84.12.1.5"); err != nil {
		t.Fatalf("update failed: %s", err)
	}
	if got := readTestFile(t, out); got != "bind 84.12.1.5\n" {
		t.Fatalf("unexpected output %q", got)
	}
}
