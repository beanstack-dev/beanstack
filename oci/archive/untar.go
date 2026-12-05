package archive

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const opaqueWhiteout = ".wh..wh..opq"

func Untar(dst string, r io.Reader) error {
	tr := tar.NewReader(r)

	for {
		hdr, err := tr.Next()
		switch {
		case err == io.EOF:
			return nil
		case err != nil:
			return fmt.Errorf("reading tar header: %w", err)
		case hdr == nil:
			continue
		}

		name := filepath.Clean(hdr.Name)
		target := filepath.Join(dst, name)

		// OCI whiteout handling.
		base := filepath.Base(name)

		// .wh..wh..opq
		if base == opaqueWhiteout {
			dir := filepath.Dir(target)

			entries, err := os.ReadDir(dir)
			if err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("reading directory: %w", err)
			}

			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), ".wh.") {
					continue
				}

				if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
					return fmt.Errorf("removing entry: %w", err)
				}
			}

			continue
		}

		// .wh.foo
		if strings.HasPrefix(base, ".wh.") {
			remove := filepath.Join(filepath.Dir(target), strings.TrimPrefix(base, ".wh."))
			if err := os.RemoveAll(remove); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("removing entry: %w", err)
			}

			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("creating directory: %w", err)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(hdr.Mode)); err != nil {
				return fmt.Errorf("creating directory: %w", err)
			}

		case tar.TypeReg:
			if err := removeExisting(target); err != nil {
				return fmt.Errorf("removing existing file: %w", err)
			}

			f, err := os.OpenFile(
				target,
				os.O_CREATE|os.O_WRONLY|os.O_TRUNC,
				os.FileMode(hdr.Mode),
			)
			if err != nil {
				return fmt.Errorf("opening file: %w", err)
			}

			if _, err := io.Copy(f, tr); err != nil {
				return errors.Join(fmt.Errorf("copying file: %w", err), f.Close())
			}

			if err := f.Close(); err != nil {
				return fmt.Errorf("closing file: %w", err)
			}

		case tar.TypeSymlink:
			if err := removeExisting(target); err != nil {
				return fmt.Errorf("removing existing file: %w", err)
			}

			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return fmt.Errorf("creating symlink: %w", err)
			}

		case tar.TypeLink:
			if err := removeExisting(target); err != nil {
				return fmt.Errorf("removing existing file: %w", err)
			}

			linkTarget := filepath.Join(dst, hdr.Linkname)

			if err := os.Link(linkTarget, target); err != nil {
				return fmt.Errorf("creating hard link: %w", err)
			}

		default:
			// Ignore unsupported entry types.
			fmt.Printf("ignoring unsupported tar entry %q (type %d)\n", hdr.Name, hdr.Typeflag)
		}

		// Apply permissions where possible.
		if hdr.Typeflag != tar.TypeSymlink {
			if err := os.Chmod(target, os.FileMode(hdr.Mode)); err != nil {
				return fmt.Errorf("applying permissions: %w", err)
			}
		}
	}
}

func removeExisting(path string) error {
	err := os.RemoveAll(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	return nil
}
