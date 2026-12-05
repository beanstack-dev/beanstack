package logging

import (
	"context"
	"io"
)

func CloseAndLog(ctx context.Context, closer io.Closer, what string) {
	err := closer.Close()
	if err != nil {
		FromContext(ctx).Debugf("closing %s: %s", what, err)
	}
}
