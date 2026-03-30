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

func (s *NodeServiceServer) ExecSql(ctx context.Context, req *proto.ExecSqlRequest) (*proto.ExecSqlResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	rows, err := dbFactory.GetDatabase().QueryRaw(ctx, req.Query.Query)
	if err != nil {
		return makeErrorResponse(err), nil
	}
	//goland:noinspection GoUnhandledErrorResult
	defer rows.Close()

	response := &types.SqlResultSuccess{}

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

	return &proto.ExecSqlResponse{
		Result: &types.SqlResult{
			Result: &types.SqlResult_Success{
				Success: response,
			},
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

func makeErrorResponse(err error) *proto.ExecSqlResponse {
	return &proto.ExecSqlResponse{
		Result: &types.SqlResult{
			Result: &types.SqlResult_Error{
				Error: &types.SqlResultError{
					Message: err.Error(),
				},
			},
		},
	}
}
