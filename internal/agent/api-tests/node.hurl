# running a query answers its columns and rows as strings
POST {{management}}/agent.NodeService/ExecSQL
Content-Type: application/json
{"query": {"query": "select 1 as one, 'a' as letter, null as missing"}}
HTTP 200
[Asserts]
jsonpath "$.result.success.columns" count == 3
jsonpath "$.result.success.columns[0]" == "one"
jsonpath "$.result.success.columns[1]" == "letter"
jsonpath "$.result.success.columns[2]" == "missing"
jsonpath "$.result.success.rows" count == 1
jsonpath "$.result.success.rows[0].row[0]" == "1"
jsonpath "$.result.success.rows[0].row[1]" == "a"
jsonpath "$.result.success.rows[0].row[2]" == "NULL"

# running a query that matches no rows answers its columns and no rows
POST {{management}}/agent.NodeService/ExecSQL
Content-Type: application/json
{"query": {"query": "select 1 as one where 1 = 0"}}
HTTP 200
[Asserts]
jsonpath "$.result.success.columns" count == 1
jsonpath "$.result.success.columns[0]" == "one"
jsonpath "$.result.success.rows" not exists

# running a query on a table that does not exist answers the database's message as a result, not as an error
POST {{management}}/agent.NodeService/ExecSQL
Content-Type: application/json
{"query": {"query": "select * from nothing_here"}}
HTTP 200
[Asserts]
jsonpath "$.result.success" not exists
jsonpath "$.result.error.message" == "no such table: nothing_here"

# running a statement that is not valid sql answers the database's message as a result
POST {{management}}/agent.NodeService/ExecSQL
Content-Type: application/json
{"query": {"query": "selec"}}
HTTP 200
[Asserts]
jsonpath "$.result.success" not exists
jsonpath "$.result.error.message" contains "syntax error"

# running sql without a query names the query
POST {{management}}/agent.NodeService/ExecSQL
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'query.query'].description" == "must not be empty"
