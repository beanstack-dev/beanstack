package db

import (
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
	"strings"
)

type SaveChangesError struct {
	Msg       string
	SQL       string
	Table     string
	Violation ConstraintViolation
}

func (e SaveChangesError) Error() string {
	return fmt.Sprintf("%s in %q", e.Msg, e.SQL)
}

type ConstraintKind string

const (
	ConstraintUnique         ConstraintKind = "unique"
	ConstraintForeignKey     ConstraintKind = "foreign_key"
	ConstraintReferenced     ConstraintKind = "referenced"
	ConstraintCheck          ConstraintKind = "check"
	ConstraintNotNull        ConstraintKind = "not_null"
	ConstraintOptimisticLock ConstraintKind = "optimistic_lock"
	ConstraintUnknown        ConstraintKind = "unknown"
)

type ConstraintViolation struct {
	Kind ConstraintKind
	Name string
}

const (
	missingReferencePrefix  = "missing reference: "
	referencedMessage       = "FOREIGN KEY constraint failed"
	uniquePrefix            = "UNIQUE constraint failed: "
	uniqueIndexPrefix       = "index '"
	checkPrefix             = "CHECK constraint failed: "
	notNullPrefix           = "NOT NULL constraint failed: "
	optimisticLockMessage   = "optimistic lock failed"
	uniqueConstraintNameTag = "uq_"
)

func ParseConstraintViolation(msg string) ConstraintViolation {
	if strings.Contains(msg, optimisticLockMessage) {
		return ConstraintViolation{Kind: ConstraintOptimisticLock}
	}

	if rest, ok := after(msg, missingReferencePrefix); ok {
		return ConstraintViolation{Kind: ConstraintForeignKey, Name: rest}
	}

	if strings.Contains(msg, referencedMessage) {
		return ConstraintViolation{Kind: ConstraintReferenced}
	}

	if rest, ok := after(msg, uniquePrefix); ok {
		return ConstraintViolation{Kind: ConstraintUnique, Name: uniqueConstraintName(rest)}
	}

	if rest, ok := after(msg, checkPrefix); ok {
		return ConstraintViolation{Kind: ConstraintCheck, Name: rest}
	}

	if rest, ok := after(msg, notNullPrefix); ok {
		return ConstraintViolation{Kind: ConstraintNotNull, Name: rest}
	}

	return ConstraintViolation{Kind: ConstraintUnknown}
}

func after(msg string, prefix string) (string, bool) {
	index := strings.Index(msg, prefix)
	if index < 0 {
		return "", false
	}

	return strings.TrimSpace(msg[index+len(prefix):]), true
}

func uniqueConstraintName(columns string) string {
	if strings.HasPrefix(columns, uniqueIndexPrefix) {
		return strings.TrimSuffix(strings.TrimPrefix(columns, uniqueIndexPrefix), "'")
	}

	table := ""

	var names []string

	for _, column := range strings.Split(columns, ",") {
		qualified := strings.TrimSpace(column)

		dot := strings.Index(qualified, ".")
		if dot < 0 {
			names = append(names, qualified)
			continue
		}

		table = qualified[:dot]
		names = append(names, qualified[dot+1:])
	}

	return uniqueConstraintNameTag + table + "_" + strings.Join(names, "_")
}

type Context interface {
	Nodes() repositories.NodeRepository
	Instances() repositories.InstanceRepository
	Volumes() repositories.VolumeRepository
	Pools() repositories.PoolRepository
	Networks() repositories.NetworkRepository
	Vnis() repositories.VniRepository
	NetworkAdapters() repositories.NetworkAdapterRepository
	IPAddresses() repositories.IPAddressRepository
	InstanceReconciliationStates() repositories.InstanceReconciliationStateRepository
	JoinedNodes() repositories.JoinedNodeRepository
	Images() repositories.ImageRepository

	SaveChanges(ctx context.Context) error
}
