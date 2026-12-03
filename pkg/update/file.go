package update

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/els0r/dynip-ng/pkg/cfg"
	"github.com/els0r/dynip-ng/pkg/logging"
	log "github.com/els0r/log"
)

// FileUpdate supplies methods to update the IP in a template and write it to an output file
type FileUpdate struct {
	templatePath      string
	outputPath        string
	outputWriteCloser io.WriteCloser
	log               log.Logger
}

// FOption can be used to configure optional parameters for the file updater
type FOption func(*FileUpdate)

// WithOutputWriteCloser allows for a more generic way of writing the output
func WithOutputWriteCloser(wc io.WriteCloser) FOption {
	return func(f *FileUpdate) {
		f.outputWriteCloser = wc
	}
}

// NewFileUpdate creates a file updater
func NewFileUpdate(cfg *cfg.FileConfig, opts ...FOption) (*FileUpdate, error) {
	f := &FileUpdate{
		templatePath: cfg.Template,
		outputPath:   cfg.Output,
		log:          logging.Get(),
	}

	// apply options
	for _, opt := range opts {
		opt(f)
	}

	if f.outputPath == "" && f.outputWriteCloser == nil {
		return nil, fmt.Errorf("file update must have an output")
	}

	return f, nil
}

// Name returns a human-readable identifier for the updater
func (f *FileUpdate) Name() string {
	return "file updater"
}

// Update takes the IP and writes it to the specified output file using the provided
// input template
func (f *FileUpdate) Update(_ context.Context, ip string) error {
	f.log.Debugf("updating file: %s", f.outputPath)

	// parse template file
	templ, err := template.ParseFiles(f.templatePath)
	if err != nil {
		return err
	}

	// render fully before touching the output, so a failing template never leaves a
	// truncated or half-written file behind
	var buf bytes.Buffer
	err = templ.Execute(&buf, ip)
	if err != nil {
		return err
	}

	// check if the output is a file
	if f.outputPath != "" {
		err = writeFileAtomic(f.outputPath, buf.Bytes())
		if errors.Is(err, fs.ErrPermission) {
			// atomic replacement needs write access to the directory and the right to keep the
			// file's owner. Without them (e.g. running unprivileged against a group-writable
			// file), fall back to rewriting the file in place
			f.log.Debugf("atomic write of %s not permitted (%s), rewriting in place", f.outputPath, err)
			return os.WriteFile(f.outputPath, buf.Bytes(), defaultOutputMode)
		}
		return err
	}
	defer func(wc io.WriteCloser) {
		wc.Close()
	}(f.outputWriteCloser)

	_, err = f.outputWriteCloser.Write(buf.Bytes())
	return err
}

// defaultOutputMode is used when the output file does not exist yet
const defaultOutputMode os.FileMode = 0o644

// writeFileAtomic replaces the file at path with data. The data is written to a temporary
// file in the same directory, synced and renamed over the target, so readers (e.g. caddy)
// only ever see the old or the new content. Mode and ownership of an existing file are kept.
// If path is a symlink, the file it points to is replaced and the link stays in place.
func writeFileAtomic(path string, data []byte) error {
	target, err := resolveOutputPath(path)
	if err != nil {
		return err
	}

	mode := defaultOutputMode
	existing, err := os.Stat(target)
	switch {
	case err == nil:
		if !existing.Mode().IsRegular() {
			return fmt.Errorf("output %q is not a regular file", target)
		}
		mode = existing.Mode().Perm()
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	// clean up the temporary file on any failure. After a successful rename this is a no-op
	defer os.Remove(tmpPath)

	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if existing != nil {
		if err = copyOwnership(tmp, existing); err != nil {
			tmp.Close()
			return err
		}
	}
	if err = tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, target)
}

// resolveOutputPath follows symlinks so that the file a link points to gets replaced instead
// of the link itself. A path that does not exist yet is returned unchanged
func resolveOutputPath(path string) (string, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return path, nil
	}
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}
