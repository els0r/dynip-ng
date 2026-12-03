//go:build !unix

package update

import "os"

// copyOwnership is a no-op on platforms without Unix file ownership
func copyOwnership(_ *os.File, _ os.FileInfo) error {
	return nil
}
