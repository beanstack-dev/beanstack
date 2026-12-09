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

type Logger interface {
	Warnf(format string, args ...any)
}

func Untar(dst string, r io.Reader, logger Logger) error {
	err := os.MkdirAll(dst, 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", dst, err)
	}

	root, err := os.OpenRoot(dst)
	if err != nil {
		return fmt.Errorf("opening %s: %w", dst, err)
	}

	err = untarInto(root, tar.NewReader(r), logger)
	if err != nil {
		return errors.Join(err, root.Close())
	}

	err = root.Close()
	if err != nil {
		return fmt.Errorf("closing %s: %w", dst, err)
	}

	return nil
}

func untarInto(root *os.Root, tr *tar.Reader, logger Logger) error {
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("reading tar header: %w", err)
		}

		err = extractEntry(root, tr, hdr, logger)
		if err != nil {
			return fmt.Errorf("extracting %q: %w", hdr.Name, err)
		}
	}
}

func extractEntry(root *os.Root, tr *tar.Reader, hdr *tar.Header, logger Logger) error {
	name := filepath.Clean(hdr.Name)
	base := filepath.Base(name)

	if base == opaqueWhiteout {
		return removeDirectoryContents(root, filepath.Dir(name))
	}

	if strings.HasPrefix(base, ".wh.") {
		target := strings.TrimPrefix(base, ".wh.")
		if target == "" || target == "." || target == ".." {
			return fmt.Errorf("whiteout names no entry: %q", target)
		}

		return removeExisting(root, filepath.Join(filepath.Dir(name), target))
	}

	err := root.MkdirAll(filepath.Dir(name), 0o755)
	if err != nil {
		return fmt.Errorf("creating parent directory: %w", err)
	}

	mode := os.FileMode(hdr.Mode & 0o777)

	switch hdr.Typeflag {
	case tar.TypeDir:
		err = root.MkdirAll(name, mode)
		if err != nil {
			return fmt.Errorf("creating directory: %w", err)
		}

	case tar.TypeReg:
		err = extractFile(root, tr, name, mode)
		if err != nil {
			return err
		}

	case tar.TypeSymlink:
		err = removeExisting(root, name)
		if err != nil {
			return err
		}

		err = root.Symlink(hdr.Linkname, name)
		if err != nil {
			return fmt.Errorf("creating symlink: %w", err)
		}

		return nil

	case tar.TypeLink:
		err = removeExisting(root, name)
		if err != nil {
			return err
		}

		err = root.Link(filepath.Clean(hdr.Linkname), name)
		if err != nil {
			return fmt.Errorf("creating hard link: %w", err)
		}

	default:
		logger.Warnf("skipping tar entry %q of unsupported type %d", hdr.Name, hdr.Typeflag)

		return nil
	}

	err = root.Chmod(name, mode)
	if err != nil {
		return fmt.Errorf("applying permissions: %w", err)
	}

	return nil
}

func extractFile(root *os.Root, tr *tar.Reader, name string, mode os.FileMode) error {
	err := removeExisting(root, name)
	if err != nil {
		return err
	}

	f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("opening file: %w", err)
	}

	_, err = io.Copy(f, tr)
	if err != nil {
		return errors.Join(fmt.Errorf("copying file: %w", err), f.Close())
	}

	err = f.Close()
	if err != nil {
		return fmt.Errorf("closing file: %w", err)
	}

	return nil
}

func removeDirectoryContents(root *os.Root, dir string) error {
	handle, err := root.Open(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("opening directory: %w", err)
	}

	entries, err := handle.ReadDir(-1)
	if err != nil {
		return errors.Join(fmt.Errorf("reading directory: %w", err), handle.Close())
	}

	err = handle.Close()
	if err != nil {
		return fmt.Errorf("closing directory: %w", err)
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".wh.") {
			continue
		}

		err = removeExisting(root, filepath.Join(dir, entry.Name()))
		if err != nil {
			return err
		}
	}

	return nil
}

func removeExisting(root *os.Root, name string) error {
	err := root.RemoveAll(name)
	if err != nil {
		return fmt.Errorf("removing %s: %w", name, err)
	}

	return nil
}
