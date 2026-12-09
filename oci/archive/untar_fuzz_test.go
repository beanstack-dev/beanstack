package archive

import (
	"archive/tar"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const maxFuzzEntries = 16

var fuzzTypeflags = []byte{tar.TypeDir, tar.TypeReg, tar.TypeSymlink, tar.TypeLink, tar.TypeFifo}

func FuzzUntarNeverTouchesAnythingOutsideTheDestination(f *testing.F) {
	f.Add([]byte{tar.TypeReg}, "../outside", "")
	f.Add([]byte{tar.TypeReg}, "../../outside", "")
	f.Add([]byte{tar.TypeReg, tar.TypeLink}, "etc/hostname\netc/shadow", "\n../outside")
	f.Add([]byte{tar.TypeLink}, "etc/shadow", "@top/outside")
	f.Add([]byte{tar.TypeSymlink, tar.TypeReg}, "escape\nescape/outside", "..\n")
	f.Add([]byte{tar.TypeSymlink, tar.TypeReg}, "escape\nescape/outside", "@top\n")
	f.Add([]byte{tar.TypeSymlink, tar.TypeReg}, "escape\nescape/outside", "/\n")
	f.Add([]byte{tar.TypeDir, tar.TypeReg, tar.TypeReg}, "var\nvar/a\nvar/.wh..wh..opq", "\n\n")
	f.Add([]byte{tar.TypeReg, tar.TypeReg}, "a\n.wh...", "\n")
	f.Add([]byte{tar.TypeFifo}, "pipe", "")

	f.Fuzz(func(t *testing.T, typeflags []byte, names string, linknames string) {
		top := t.TempDir()
		destination := filepath.Join(top, "a", "root")
		sentinels := []string{filepath.Join(top, "outside"), filepath.Join(top, "a", "outside")}
		require.NoError(t, os.Mkdir(filepath.Join(top, "a"), 0o755))

		for _, sentinel := range sentinels {
			require.NoError(t, os.WriteFile(sentinel, []byte("sentinel"), 0o600))
		}

		archive, ok := buildFuzzTar(typeflags, names, strings.ReplaceAll(linknames, "@top", top))
		if !ok {
			return
		}

		_ = Untar(destination, archive, &recordingLogger{})

		assert.ElementsMatch(t, []string{"a", "a/outside", "a/root", "outside"}, entriesOutside(t, top, destination))

		for _, sentinel := range sentinels {
			assert.Equal(t, "sentinel", readFile(t, sentinel))

			info, err := os.Lstat(sentinel)
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o600), info.Mode())

			stat, ok := info.Sys().(*syscall.Stat_t)
			require.True(t, ok)
			assert.Equal(t, uint64(1), stat.Nlink)
		}
	})
}

func entriesOutside(t *testing.T, top string, destination string) []string {
	t.Helper()

	var entries []string

	err := filepath.WalkDir(top, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if path == top {
			return nil
		}

		relative, err := filepath.Rel(top, path)
		if err != nil {
			return err
		}

		entries = append(entries, relative)

		if path == destination {
			return filepath.SkipDir
		}

		return nil
	})
	require.NoError(t, err)

	return entries
}

func buildFuzzTar(typeflags []byte, names string, linknames string) (*bytes.Buffer, bool) {
	nameList := strings.Split(names, "\n")
	linknameList := strings.Split(linknames, "\n")
	count := min(len(typeflags), len(nameList), maxFuzzEntries)

	buffer := &bytes.Buffer{}
	writer := tar.NewWriter(buffer)

	for i := range count {
		linkname := ""
		if i < len(linknameList) {
			linkname = linknameList[i]
		}

		header := &tar.Header{
			Typeflag: fuzzTypeflags[int(typeflags[i])%len(fuzzTypeflags)],
			Name:     nameList[i],
			Linkname: linkname,
			Mode:     0o755,
		}

		content := []byte(nameList[i])
		if header.Typeflag == tar.TypeReg {
			header.Size = int64(len(content))
		}

		err := writer.WriteHeader(header)
		if err != nil {
			return nil, false
		}

		if header.Typeflag == tar.TypeReg {
			_, err = writer.Write(content)
			if err != nil {
				return nil, false
			}
		}
	}

	err := writer.Close()
	if err != nil {
		return nil, false
	}

	return buffer, true
}
