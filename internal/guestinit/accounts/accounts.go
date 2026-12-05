package accounts

import (
	"beanstack/internal/guestinit/durable"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
)

const (
	DefaultShell = "/bin/sh"

	passwdPath = "/etc/passwd"
	groupPath  = "/etc/group"
	shadowPath = "/etc/shadow"

	firstUnreservedUid = 1000
	lastUnreservedUid  = 60000

	homeDirectoryMode = 0o755
)

type User struct {
	Name  string
	Uid   uint32
	Gid   uint32
	Home  string
	Shell string
}

func (u *User) LoginShell() string {
	if u.Shell == "" {
		return DefaultShell
	}

	return u.Shell
}

func ParseId(value string) (uint32, error) {
	id, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return 0, err
	}

	return uint32(id), nil
}

func Lookup(name string) (*User, error) {
	raw, err := os.ReadFile(passwdPath)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", passwdPath, err)
	}

	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 6 || fields[0] != name {
			continue
		}

		uid, err := ParseId(fields[2])
		if err != nil {
			return nil, fmt.Errorf("parsing uid for %s: %w", name, err)
		}

		gid, err := ParseId(fields[3])
		if err != nil {
			return nil, fmt.Errorf("parsing gid for %s: %w", name, err)
		}

		shell := ""
		if len(fields) > 6 {
			shell = fields[6]
		}

		return &User{Name: name, Uid: uid, Gid: gid, Home: fields[5], Shell: shell}, nil
	}

	return nil, nil
}

func Create(name string, shell string) (*User, error) {
	uid, err := nextFreeUid()
	if err != nil {
		return nil, err
	}

	home := "/home/" + name

	err = appendLine(groupPath, fmt.Sprintf("%s:x:%d:", name, uid))
	if err != nil {
		return nil, err
	}

	err = appendLine(shadowPath, fmt.Sprintf("%s:!:::::::", name))
	if err != nil {
		return nil, err
	}

	err = os.MkdirAll(home, homeDirectoryMode)
	if err != nil {
		return nil, fmt.Errorf("creating %s: %w", home, err)
	}

	err = os.Chown(home, int(uid), int(uid))
	if err != nil {
		return nil, fmt.Errorf("chowning %s: %w", home, err)
	}

	err = appendLine(passwdPath, fmt.Sprintf("%s:x:%d:%d::%s:%s", name, uid, uid, home, shell))
	if err != nil {
		return nil, err
	}

	return &User{Name: name, Uid: uid, Gid: uid, Home: home, Shell: shell}, nil
}

func nextFreeUid() (uint32, error) {
	raw, err := os.ReadFile(passwdPath)
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", passwdPath, err)
	}

	highest := uint32(firstUnreservedUid - 1)

	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 3 {
			continue
		}

		uid, err := ParseId(fields[2])
		if err != nil {
			continue
		}

		if uid >= firstUnreservedUid && uid < lastUnreservedUid && uid > highest {
			highest = uid
		}
	}

	return highest + 1, nil
}

func appendLine(filePath string, line string) error {
	file, err := os.OpenFile(filePath, os.O_RDWR|os.O_CREATE, 0o644) //nolint:gosec // Callers pass the fixed account database paths.
	if err != nil {
		return fmt.Errorf("opening %s: %w", filePath, err)
	}

	err = appendLineToOpenFile(file, filePath, line)
	if err != nil {
		return errors.Join(err, file.Close())
	}

	err = file.Close()
	if err != nil {
		return fmt.Errorf("closing %s: %w", filePath, err)
	}

	return durable.SyncDirectory(path.Dir(filePath))
}

func appendLineToOpenFile(file *os.File, filePath string, line string) error {
	needsNewline, err := endsMidLine(file)
	if err != nil {
		return fmt.Errorf("inspecting %s: %w", filePath, err)
	}

	prefix := ""
	if needsNewline {
		prefix = "\n"
	}

	_, err = file.Seek(0, io.SeekEnd)
	if err != nil {
		return fmt.Errorf("seeking %s: %w", filePath, err)
	}

	_, err = file.WriteString(prefix + line + "\n")
	if err != nil {
		return fmt.Errorf("appending to %s: %w", filePath, err)
	}

	err = file.Sync()
	if err != nil {
		return fmt.Errorf("syncing %s: %w", filePath, err)
	}

	return nil
}

func endsMidLine(file *os.File) (bool, error) {
	info, err := file.Stat()
	if err != nil {
		return false, err
	}

	if info.Size() == 0 {
		return false, nil
	}

	last := make([]byte, 1)

	_, err = file.ReadAt(last, info.Size()-1)
	if err != nil {
		return false, err
	}

	return last[0] != '\n', nil
}
