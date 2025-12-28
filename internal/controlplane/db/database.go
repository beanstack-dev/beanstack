package db

import "context"

type Database interface {
	InitLeaderLock(ctx context.Context) error
	TryBecomeLeader(ctx context.Context, id string) (bool, error)
	TryRemainLeader(ctx context.Context, id string) (bool, error)
	Migrate(ctx context.Context) error
	NewContext(ctx context.Context) (Context, error)
}
