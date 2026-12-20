package management

import "beanstack/internal/shared/violations"

func (req *ExecSQLRequest) Validate() error {
	var v violations.List

	v.RequireNotEmpty("query.query", req.GetQuery().GetQuery())

	return v.Err()
}
