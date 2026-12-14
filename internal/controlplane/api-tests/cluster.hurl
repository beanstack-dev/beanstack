# running a query on the control plane answers its columns and rows
POST {{northbound}}/northbound.ClusterService/ControlPlaneSQL
Content-Type: application/json
{"query": {"query": "select 1 as one"}}
HTTP 200
[Asserts]
jsonpath "$.result.success.columns[0]" == "one"
jsonpath "$.result.success.rows[0].row[0]" == "1"

# a query the database refuses answers its error in the result
POST {{northbound}}/northbound.ClusterService/ControlPlaneSQL
Content-Type: application/json
{"query": {"query": "select * from api_tests_no_such_table"}}
HTTP 200
[Asserts]
jsonpath "$.result.error.message" contains "no such table"

# a write statement answers its refusal in the result
POST {{northbound}}/northbound.ClusterService/ControlPlaneSQL
Content-Type: application/json
{"query": {"query": "update networks set name = 'x' where 1 = 0"}}
HTTP 200
[Asserts]
jsonpath "$.result.error.message" contains "change database"

# running a control plane query without a query names the query
POST {{northbound}}/northbound.ClusterService/ControlPlaneSQL
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'query.query'].description" == "must not be empty"

# running a node query without a node or a query names both
POST {{northbound}}/northbound.ClusterService/NodeSQL
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'node_id'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'query.query'].description" == "must not be empty"

# running a query on an unknown node by id answers node not found
POST {{northbound}}/northbound.ClusterService/NodeSQL
Content-Type: application/json
{"nodeId": "00000000-0000-4000-8000-000000000000", "query": {"query": "select 1"}}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "node not found"

# running a query on an unknown node by machine id answers node not found
POST {{northbound}}/northbound.ClusterService/NodeSQL
Content-Type: application/json
{"nodeId": "api-tests-no-such-machine", "query": {"query": "select 1"}}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "node not found"

# checking the health of a node without a node names the node
POST {{northbound}}/northbound.ClusterService/NodeHealthCheck
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'node_id'].description" == "must not be empty"

# checking the health of an unknown node answers node not found
POST {{northbound}}/northbound.ClusterService/NodeHealthCheck
Content-Type: application/json
{"nodeId": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "node not found"

# joining a node without a host names the host
POST {{northbound}}/northbound.ClusterService/JoinWorkerNode
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'node_host'].description" == "must not be empty"

# joining a node with a port out of range names the port
POST {{northbound}}/northbound.ClusterService/JoinWorkerNode
Content-Type: application/json
{"nodeHost": "127.0.0.1", "nodePort": 70000}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'node_port'].description" == "must be between 1 and 65535, or 0 for the default bootstrap port"

# joining a node with a fingerprint that is not hex names the fingerprint
POST {{northbound}}/northbound.ClusterService/JoinWorkerNode
Content-Type: application/json
{"nodeHost": "127.0.0.1", "nodePort": 1, "nodeFingerprint": "not-hex"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'node_fingerprint'].description" == "must be hex"

# joining a node that cannot be reached answers unavailable
POST {{northbound}}/northbound.ClusterService/JoinWorkerNode
Content-Type: application/json
{"nodeHost": "127.0.0.1", "nodePort": 1}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"
jsonpath "$.message" == "the node could not be reached"

# a request with an unknown field is refused, naming the field
POST {{northbound}}/northbound.ClusterService/NodeHealthCheck
Content-Type: application/json
{"id": "x"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "unknown field \"id\""
