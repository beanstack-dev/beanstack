package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type ListWorkerNodesQuery struct {
	NodePool string
}

type ListWorkerNodesResult struct {
	Nodes []*models.Node
}

type ListWorkerNodesHandler struct {
	dbFactory db.Factory
}

func NewListWorkerNodesHandler(dbFactory db.Factory) *ListWorkerNodesHandler {
	return &ListWorkerNodesHandler{
		dbFactory: dbFactory,
	}
}

func (h *ListWorkerNodesHandler) Handle(ctx context.Context, query ListWorkerNodesQuery) (ListWorkerNodesResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return ListWorkerNodesResult{}, fmt.Errorf("creating db context: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter()
	if query.NodePool != "" {
		nodeFilter = nodeFilter.WithNodePool(query.NodePool)
	}

	nodes, err := dbContext.Nodes().List(ctx, nodeFilter)
	if err != nil {
		return ListWorkerNodesResult{}, fmt.Errorf("getting nodes: %w", err)
	}

	return ListWorkerNodesResult{Nodes: nodes}, nil
}

type ListNodePoolsQuery struct{}

type ListNodePoolsResult struct {
	NodePools []string
}

type ListNodePoolsHandler struct {
	dbFactory db.Factory
}

func NewListNodePoolsHandler(dbFactory db.Factory) *ListNodePoolsHandler {
	return &ListNodePoolsHandler{
		dbFactory: dbFactory,
	}
}

func (h *ListNodePoolsHandler) Handle(ctx context.Context, _ ListNodePoolsQuery) (ListNodePoolsResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return ListNodePoolsResult{}, fmt.Errorf("creating db context: %w", err)
	}

	nodePools, err := dbContext.Nodes().ListNodePools(ctx)
	if err != nil {
		return ListNodePoolsResult{}, fmt.Errorf("getting node pools: %w", err)
	}

	return ListNodePoolsResult{NodePools: nodePools}, nil
}

type NodeHealthCheckQuery struct {
	Node string
}

type NodeHealthCheckResult struct {
	Health healthCheck.Response
}

type NodeHealthCheckHandler struct {
	dbFactory db.Factory
}

func NewNodeHealthCheckHandler(dbFactory db.Factory) *NodeHealthCheckHandler {
	return &NodeHealthCheckHandler{
		dbFactory: dbFactory,
	}
}

func (h *NodeHealthCheckHandler) Handle(ctx context.Context, query NodeHealthCheckQuery) (NodeHealthCheckResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return NodeHealthCheckResult{}, fmt.Errorf("creating db context: %w", err)
	}

	node, err := services.ResolveNode(ctx, dbContext, query.Node)
	if err != nil {
		return NodeHealthCheckResult{}, err
	}

	response, err := http.Get(fmt.Sprintf("http://%s:%d/health", node.GetAddress(), node.GetHealthPort()))
	if err != nil {
		return NodeHealthCheckResult{}, fmt.Errorf("making health check request: %w", err)
	}
	defer logging.CloseAndLog(ctx, response.Body, "health check response body")

	var health healthCheck.Response

	err = json.NewDecoder(response.Body).Decode(&health)
	if err != nil {
		return NodeHealthCheckResult{}, fmt.Errorf("decoding health check response: %w", err)
	}

	return NodeHealthCheckResult{Health: health}, nil
}
