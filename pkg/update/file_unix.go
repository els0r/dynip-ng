//go:build unix

package update

import (
	"os"
	"syscall"
)

// copyOwnership gives f the owner and group of the file described by fi
func copyOwnership(f *os.File, fi os.FileInfo) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	return f.Chown(int(st.Uid), int(st.Gid))
}
