package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type NodeServiceServer struct {
	proto.UnimplementedNodeServiceServer
}

func NewNodeServiceServer() *NodeServiceServer {
	return &NodeServiceServer{}
}

func (s *NodeServiceServer) ExecSql(ctx context.Context, req *types.SqlQuery) (*types.SqlResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	rows, err := dbFactory.GetDatabase().QueryRaw(ctx, req.Query)
	if err != nil {
		return makeErrorResponse(err), nil
	}
	defer rows.Close()

	response := &types.SqlResponseSuccess{}

	columns, err := rows.Columns()
	if err != nil {
		return makeErrorResponse(err), nil
	}

	response.Columns = columns

	for rows.Next() {
		values := make([]interface{}, len(columns))
		scanArgs := make([]interface{}, len(values))
		for i := range values {
			scanArgs[i] = &values[i]
		}

		err = rows.Scan(scanArgs...)
		if err != nil {
			return makeErrorResponse(err), nil
		}

		stringValues := make([]string, len(values))
		for i, v := range values {
			stringValues[i] = stringify(v)
		}

		response.Rows = append(response.Rows, &types.SqlRow{
			Row: stringValues,
		})
	}

	return &types.SqlResponse{
		Response: &types.SqlResponse_Success{
			Success: response,
		},
	}, nil
}

func stringify(v interface{}) string {
	if v == nil {
		return "NULL"
	}

	switch t := v.(type) {
	case []byte:
		return string(t)
	default:
		return fmt.Sprint(t)
	}
}

func makeErrorResponse(err error) *types.SqlResponse {
	return &types.SqlResponse{
		Response: &types.SqlResponse_Error{
			Error: &types.SqlResponseError{
				Message: err.Error(),
			},
		},
	}
}
