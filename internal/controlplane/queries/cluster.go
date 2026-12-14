package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/The127/ioc"
)

type ListWorkerNodesQuery struct {
	NodePool string
}

type ListWorkerNodesResult struct {
	Nodes []*models.Node
}

func HandleListWorkerNodes(ctx context.Context, query ListWorkerNodesQuery) (ListWorkerNodesResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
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

func HandleListNodePools(ctx context.Context, _ ListNodePoolsQuery) (ListNodePoolsResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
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

func HandleNodeHealthCheck(ctx context.Context, query NodeHealthCheckQuery) (NodeHealthCheckResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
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
