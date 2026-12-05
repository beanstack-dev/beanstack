package quorum

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/shared/logging"
	"context"
	"time"

	"github.com/google/uuid"
)

type LeaderChangeCallback func(isLeader bool)

func RunLeaderElector(ctx context.Context, database db.Database, singleNode bool, callback LeaderChangeCallback) {
	if singleNode {
		logging.FromContext(ctx).Warn("Running in single node mode. This is not recommended for production.")
		callback(true)

		return
	}

	logging.FromContext(ctx).Info("starting leader elector")

	err := database.InitLeaderLock(ctx)
	if err != nil {
		logging.FromContext(ctx).Panicf("initializing leader lock table: %s", err)
	}

	isLeader := false

	go func() {
		instanceId := uuid.New().String()

		time.Sleep(time.Second * 1) // waiting a second before starting leader-election makes the process more stable

		ticker := time.NewTicker(time.Second * 20)
		defer ticker.Stop()

	loop:
		for {
			if isLeader {
				logging.FromContext(ctx).Debugf("extending leader lock")

				remainedLeader, err := database.TryRemainLeader(ctx, instanceId)
				if err != nil {
					logging.FromContext(ctx).Panicf("extending leader lock: %s", err)
				}

				if !remainedLeader {
					logging.FromContext(ctx).Debugf("lost leader lock")

					go callback(false)

					isLeader = false
				}
			} else {
				logging.FromContext(ctx).Debugf("trying to acquire leader lock")

				becameLeader, err := database.TryBecomeLeader(ctx, instanceId)
				if err != nil {
					logging.FromContext(ctx).Panicf("initializing leader lock: %s", err)
				}

				if becameLeader {
					logging.FromContext(ctx).Debugf("acquired leader lock")

					go callback(true)

					isLeader = true
				}
			}

			logging.FromContext(ctx).Debugf("waiting for next leader election cycle")

			select {
			case <-ticker.C:
				continue

			case <-ctx.Done():
				logging.FromContext(ctx).Info("context canceled, stopping leader elector")
				break loop
			}
		}

		logging.FromContext(ctx).Info("leader elector stopped")
	}()
}
