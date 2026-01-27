package ns

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"runtime"
	"sync"

	"golang.org/x/sys/unix"
)

func RunInNamespace(nstype int, nsfd int, fn func()) {
	nspath := path.Join("/var/run/netns", nsname)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		runtime.LockOSThread()

		netnsFile, err := os.Open(nspath)
		if errors.Is(err, fs.ErrNotExist) {
			fmt.Printf("Network namespace %s does not exist.\n", nsname)
			return
		}

		if err != nil {
			fmt.Printf("Failed to open namespace file %s: %v\n", nspath, err)
			return
		}

		//goland:noinspection GoUnhandledErrorResult
		defer netnsFile.Close()

		err = unix.Setns(int(netnsFile.Fd()), unix.CLONE_NEWNET)
		if err != nil {
			fmt.Printf("Failed to enter namespace %s: %v\n", nsname, err)
		}

		fn()
	}()
	wg.Wait()
}
