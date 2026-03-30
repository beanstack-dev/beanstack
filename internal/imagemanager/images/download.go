package images

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
)

func downloadSingleFile(
	ctx context.Context,
	src *RemoteSource,
	artifactDirectory string,
	targetFilename string,
) error {
	target := path.Join(artifactDirectory, targetFilename)

	req, err := http.NewRequestWithContext(ctx, "GET", src.url, nil)
	if err != nil {
		return err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	//goland:noinspection GoUnhandledErrorResult
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("checking status code: %s", resp.Status)
	}

	out, err := os.Create(target)
	if err != nil {
		return fmt.Errorf("creating target file: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	if err != nil {
		return fmt.Errorf("downloading image: %w", err)
	}

	return nil
}
