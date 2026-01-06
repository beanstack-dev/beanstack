package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
	"beanstack/internal/utils/change"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type instanceReconciliationState struct {
	instanceId            string
	lastReconciledVersion int
}

func scanInstanceReconciliationState(values []any) (*instanceReconciliationState, error) {
	counter := utils.NewCounter()

	instanceId := values[counter.Next()].(string)

	lastReconciledVersion, err := values[counter.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing last reconciled version: %w", err)
	}

	return &instanceReconciliationState{
		instanceId:            instanceId,
		lastReconciledVersion: int(lastReconciledVersion),
	}, nil
}

func mapInstanceReconciliationState(s *repositories.InstanceReconciliationState) *instanceReconciliationState {
	return &instanceReconciliationState{
		instanceId:            s.GetInstanceId().String(),
		lastReconciledVersion: mapVersion(s.GetLastReconciledVersion()),
	}
}

func (s *instanceReconciliationState) Map() *repositories.InstanceReconciliationState {
	return repositories.NewInstanceReconciliationStateFromDB(
		uuid.MustParse(s.instanceId),
		s.lastReconciledVersion,
	)
}

type InstanceReconciliationStateRespository struct {
	client        *rqlitehttp.Client
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteInstanceReconciliationStateRepository(client *rqlitehttp.Client, tracker *change.Tracker, itemType int) *InstanceReconciliationStateRespository {
	return &InstanceReconciliationStateRespository{
		client:        client,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *InstanceReconciliationStateRespository) selectQuery(filter *repositories.InstanceReconciliationStateFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"instance_id",
		"last_reconciled_version",
	).From("instance_reconciliation_states")

	if filter.HasInstanceId() {
		s.Where(s.Equal("instance_id", filter.GetInstanceId().String()))
	}

	return s
}

func (r *InstanceReconciliationStateRespository) Any(ctx context.Context, filter *repositories.InstanceReconciliationStateFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrInstanceReconciliationStateNotFound) {
		return false, nil
	}

	return true, err
}

func (r *InstanceReconciliationStateRespository) FirstOrNil(ctx context.Context, filter *repositories.InstanceReconciliationStateFilter) (*repositories.InstanceReconciliationState, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrInstanceReconciliationStateNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *InstanceReconciliationStateRespository) First(ctx context.Context, filter *repositories.InstanceReconciliationStateFilter) (*repositories.InstanceReconciliationState, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	response, err := r.client.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return nil, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, repositories.ErrInstanceReconciliationStateNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrInstanceReconciliationStateNotFound
	}

	state, err := scanInstanceReconciliationState(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning instance reconciliation state: %w", err)
	}

	return state.Map(), nil
}

func (r *InstanceReconciliationStateRespository) ListMissedReconciliations(ctx context.Context) ([]*repositories.InstanceReconciliationState, error) {
	s := r.selectQuery(repositories.NewInstanceReconciliationStateFilter())

	s.Join("instances", "instance_reconciliation_states.instance_id = instances.id")
	s.Where("instance_reconciliation_states.last_reconciled_version < instances.version")

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	response, err := r.client.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return nil, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, nil
	}

	result := results[0]
	var states []*repositories.InstanceReconciliationState
	for _, values := range result.Values {
		state, err := scanInstanceReconciliationState(values)
		if err != nil {
			return nil, fmt.Errorf("scanning instance reconciliation state: %w", err)
		}

		states = append(states, state.Map())
	}

	return states, nil
}

func (r *InstanceReconciliationStateRespository) Upsert(state *repositories.InstanceReconciliationState) {
	// -1 for the non-normal change type, it's the only possible operation on this repository
	r.changeTracker.Add(change.NewEntry(-1, r.itemType, mapInstanceReconciliationState(state)))
}

func (r *InstanceReconciliationStateRespository) CreateUpsertStatement(state *repositories.InstanceReconciliationState) *rqlitehttp.SQLStatement {
	mapped := mapInstanceReconciliationState(state)

	s := sqlbuilder.ReplaceInto("instance_reconciliation_states").
		Cols(
			"instance_id",
			"last_reconciled_version",
		)
	s.Values(
		mapped.instanceId,
		mapped.lastReconciledVersion,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}
