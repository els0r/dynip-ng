package cfg

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckPermissions(t *testing.T) {
	var tests = []struct {
		mode    os.FileMode
		wantErr bool
	}{
		{0o600, false},
		{0o400, false},
		{0o640, true},
		{0o644, true},
		{0o604, true},
	}

	dir := t.TempDir()
	for _, test := range tests {
		t.Run(test.mode.String(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "dynip-ng.yaml")
			if err := os.WriteFile(path, []byte("---\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, test.mode); err != nil {
				t.Fatal(err)
			}
			err := CheckPermissions(path)
			if (err != nil) != test.wantErr {
				t.Fatalf("mode %04o: got err %v, want error: %v", test.mode, err, test.wantErr)
			}
		})
	}

	t.Run("missing file", func(t *testing.T) {
		if err := CheckPermissions(filepath.Join(dir, "missing")); err == nil {
			t.Fatal("expected error for missing file")
		}
	})
}
