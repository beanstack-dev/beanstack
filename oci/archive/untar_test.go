package archive

import (
	"archive/tar"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type entry struct {
	header  tar.Header
	content string
}

type recordingLogger struct {
	mutex    sync.Mutex
	warnings []string
}

func (l *recordingLogger) Warnf(format string, args ...any) {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	l.warnings = append(l.warnings, fmt.Sprintf(format, args...))
}

func buildTar(t *testing.T, entries []entry) *bytes.Buffer {
	t.Helper()

	buffer := &bytes.Buffer{}
	writer := tar.NewWriter(buffer)

	for _, e := range entries {
		header := e.header
		header.Size = int64(len(e.content))

		require.NoError(t, writer.WriteHeader(&header))

		_, err := writer.Write([]byte(e.content))
		require.NoError(t, err)
	}

	require.NoError(t, writer.Close())

	return buffer
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path) //nolint:gosec // The test wrote the file.
	require.NoError(t, err)

	return string(content)
}

func file(name string, content string) entry {
	return entry{header: tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644}, content: content}
}

func directory(name string) entry {
	return entry{header: tar.Header{Typeflag: tar.TypeDir, Name: name, Mode: 0o755}}
}

func symlink(name string, target string) entry {
	return entry{header: tar.Header{Typeflag: tar.TypeSymlink, Name: name, Linkname: target}}
}

func hardLink(name string, target string) entry {
	return entry{header: tar.Header{Typeflag: tar.TypeLink, Name: name, Linkname: target, Mode: 0o644}}
}

func TestUntarExtractsFilesDirectoriesAndLinks(t *testing.T) {
	t.Parallel()

	// arrange
	destination := filepath.Join(t.TempDir(), "rootfs")
	archive := buildTar(t, []entry{
		directory("etc/"),
		file("etc/hostname", "guest\n"),
		symlink("etc/alias", "hostname"),
		hardLink("etc/copy", "etc/hostname"),
		symlink("bin", "/usr/bin"),
	})

	// act
	err := Untar(destination, archive, &recordingLogger{})

	// assert
	require.NoError(t, err)

	assert.Equal(t, "guest\n", readFile(t, filepath.Join(destination, "etc", "hostname")))

	alias, err := os.Readlink(filepath.Join(destination, "etc", "alias"))
	require.NoError(t, err)
	assert.Equal(t, "hostname", alias)

	assert.Equal(t, "guest\n", readFile(t, filepath.Join(destination, "etc", "copy")))

	bin, err := os.Readlink(filepath.Join(destination, "bin"))
	require.NoError(t, err)
	assert.Equal(t, "/usr/bin", bin)
}

func TestUntarRefusesEntriesThatEscapeTheDestination(t *testing.T) {
	t.Parallel()

	cases := map[string][]entry{
		"a file name climbing out with ..": {
			file("../outside", "escaped"),
		},
		"a hard link to a file outside": {
			hardLink("etc/shadow", "../outside"),
		},
		"a file written through a symlink pointing outside": {
			symlink("escape", ".."),
			file("escape/outside", "escaped"),
		},
	}

	for description, entries := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// arrange
			parent := t.TempDir()
			destination := filepath.Join(parent, "rootfs")
			outside := filepath.Join(parent, "outside")
			require.NoError(t, os.WriteFile(outside, []byte("host"), 0o600))
			archive := buildTar(t, entries)

			// act
			err := Untar(destination, archive, &recordingLogger{})

			// assert
			require.Error(t, err)

			assert.Equal(t, "host", readFile(t, outside))
			assert.NoFileExists(t, filepath.Join(destination, "etc", "shadow"))
		})
	}
}

func TestUntarAppliesWhiteouts(t *testing.T) {
	t.Parallel()

	// arrange
	destination := filepath.Join(t.TempDir(), "rootfs")
	lower := buildTar(t, []entry{
		file("etc/removed", "x"),
		file("var/cache/a", "x"),
		file("var/cache/b", "x"),
	})
	upper := buildTar(t, []entry{
		file("etc/.wh.removed", ""),
		file("var/cache/.wh..wh..opq", ""),
	})
	require.NoError(t, Untar(destination, lower, &recordingLogger{}))

	// act
	err := Untar(destination, upper, &recordingLogger{})

	// assert
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(destination, "etc", "removed"))
	assert.NoFileExists(t, filepath.Join(destination, "etc", ".wh.removed"))
	assert.NoFileExists(t, filepath.Join(destination, "var", "cache", "a"))
	assert.NoFileExists(t, filepath.Join(destination, "var", "cache", "b"))
	assert.DirExists(t, filepath.Join(destination, "var", "cache"))
}

func TestUntarRefusesWhiteoutsThatNameNoEntry(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"a whiteout of the directory it is in":     "etc/.wh..",
		"a whiteout of the directory above":        "etc/.wh...",
		"a whiteout with an empty name":            "etc/.wh.",
		"a whiteout of the destination at the top": ".wh..",
	}

	for description, name := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// arrange
			destination := filepath.Join(t.TempDir(), "rootfs")
			lower := buildTar(t, []entry{file("etc/hostname", "guest\n")})
			upper := buildTar(t, []entry{file(name, "")})
			require.NoError(t, Untar(destination, lower, &recordingLogger{}))

			// act
			err := Untar(destination, upper, &recordingLogger{})

			// assert
			require.ErrorContains(t, err, "whiteout names no entry")
			assert.Equal(t, "guest\n", readFile(t, filepath.Join(destination, "etc", "hostname")))
		})
	}
}

func TestUntarSkipsUnsupportedEntryTypesWithAWarning(t *testing.T) {
	t.Parallel()

	// arrange
	destination := filepath.Join(t.TempDir(), "rootfs")
	logger := &recordingLogger{}
	archive := buildTar(t, []entry{
		{header: tar.Header{Typeflag: tar.TypeFifo, Name: "run/pipe", Mode: 0o644}},
		file("etc/hostname", "guest\n"),
	})

	// act
	err := Untar(destination, archive, logger)

	// assert
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(destination, "etc", "hostname"))
	assert.NoFileExists(t, filepath.Join(destination, "run", "pipe"))
	assert.Len(t, logger.warnings, 1)
}

func TestUntarKeepsPermissionBitsAndDropsSpecialBits(t *testing.T) {
	t.Parallel()

	// arrange
	destination := filepath.Join(t.TempDir(), "rootfs")
	archive := buildTar(t, []entry{
		{header: tar.Header{Typeflag: tar.TypeDir, Name: "srv/", Mode: 0o750}},
		{header: tar.Header{Typeflag: tar.TypeReg, Name: "srv/tool", Mode: 0o4640}, content: "#!/bin/sh\n"},
	})

	// act
	err := Untar(destination, archive, &recordingLogger{})

	// assert
	require.NoError(t, err)

	directoryInfo, err := os.Stat(filepath.Join(destination, "srv"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o750), directoryInfo.Mode().Perm())

	fileInfo, err := os.Stat(filepath.Join(destination, "srv", "tool"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), fileInfo.Mode().Perm())
	assert.Zero(t, fileInfo.Mode()&os.ModeSetuid)
}
