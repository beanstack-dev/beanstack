package commands

import (
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
)

type ExecSQLCommand struct {
	Query string
}

type ExecSQLResult struct {
	Result *types.SqlResult
}

type ExecSQLHandler struct {
	dbFactory db.Factory
}

func NewExecSQLHandler(dbFactory db.Factory) *ExecSQLHandler {
	return &ExecSQLHandler{
		dbFactory: dbFactory,
	}
}

func (h *ExecSQLHandler) Handle(ctx context.Context, command ExecSQLCommand) (ExecSQLResult, error) {
	rows, err := h.dbFactory.GetDatabase().QueryRaw(ctx, command.Query)
	if err != nil {
		return sqlFailure(err), nil
	}
	defer logging.CloseAndLog(ctx, rows, "query rows")

	success := &types.SqlResultSuccess{}

	columns, err := rows.Columns()
	if err != nil {
		return sqlFailure(err), nil
	}

	success.Columns = columns

	for rows.Next() {
		values := make([]interface{}, len(columns))

		scanArgs := make([]interface{}, len(values))
		for i := range values {
			scanArgs[i] = &values[i]
		}

		err = rows.Scan(scanArgs...)
		if err != nil {
			return sqlFailure(err), nil
		}

		stringValues := make([]string, len(values))
		for i, v := range values {
			stringValues[i] = stringify(v)
		}

		success.Rows = append(success.Rows, &types.SqlRow{
			Row: stringValues,
		})
	}

	return ExecSQLResult{
		Result: &types.SqlResult{
			Result: &types.SqlResult_Success{
				Success: success,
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

func sqlFailure(err error) ExecSQLResult {
	return ExecSQLResult{
		Result: &types.SqlResult{
			Result: &types.SqlResult_Error{
				Error: &types.SqlResultError{
					Message: err.Error(),
				},
			},
		},
	}
}
