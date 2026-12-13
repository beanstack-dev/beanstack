# creating a local pool answers its id
POST {{northbound}}/northbound.PoolService/CreatePool
Content-Type: application/json
{"name": "api-tests-pool", "local": {}}
HTTP 200
[Captures]
pool_id: jsonpath "$.id"
[Asserts]
jsonpath "$.id" matches /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

# inspecting a pool by id answers its name, driver, scope and status
POST {{northbound}}/northbound.PoolService/InspectPool
Content-Type: application/json
{"identifier": "{{pool_id}}"}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{pool_id}}"
jsonpath "$.name" == "api-tests-pool"
jsonpath "$.local" exists
jsonpath "$.scope" == "POOL_SCOPE_NODE_LOCAL"
jsonpath "$.status" matches /^POOL_STATUS_(PENDING|READY)$/

# inspecting a pool by name answers the same pool
POST {{northbound}}/northbound.PoolService/InspectPool
Content-Type: application/json
{"identifier": "api-tests-pool"}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{pool_id}}"

# creating a pool with a taken name answers already exists
POST {{northbound}}/northbound.PoolService/CreatePool
Content-Type: application/json
{"name": "api-tests-pool", "local": {}}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "a pool with this name already exists"

# creating a pool with a taken id answers already exists
POST {{northbound}}/northbound.PoolService/CreatePool
Content-Type: application/json
{"id": "{{pool_id}}", "name": "api-tests-pool-same-id", "local": {}}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "a pool with this id already exists"

# creating a pool without a driver names the driver
POST {{northbound}}/northbound.PoolService/CreatePool
Content-Type: application/json
{"name": "api-tests-pool-no-driver"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'driver'].description" == "must be specified"

# creating a pool without a name succeeds
POST {{northbound}}/northbound.PoolService/CreatePool
Content-Type: application/json
{"local": {}}
HTTP 200
[Captures]
unnamed_pool_id: jsonpath "$.id"

# a pool created without a name is named after its id
POST {{northbound}}/northbound.PoolService/InspectPool
Content-Type: application/json
{"identifier": "{{unnamed_pool_id}}"}
HTTP 200
[Asserts]
jsonpath "$.name" == "{{unnamed_pool_id}}"

# creating a pool named after its own id succeeds
POST {{northbound}}/northbound.PoolService/CreatePool
Content-Type: application/json
{"id": "5b0c1d1e-0000-4000-8000-000000000001", "name": "5b0c1d1e-0000-4000-8000-000000000001", "local": {}}
HTTP 200
[Asserts]
jsonpath "$.id" == "5b0c1d1e-0000-4000-8000-000000000001"

# creating a pool named after another uuid names the name
POST {{northbound}}/northbound.PoolService/CreatePool
Content-Type: application/json
{"name": "5b0c1d1e-0000-4000-8000-000000000000", "local": {}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'name'].description" == "must not be a uuid other than id"

# creating a pool with an id that is not a uuid names the id
POST {{northbound}}/northbound.PoolService/CreatePool
Content-Type: application/json
{"id": "not-a-uuid", "name": "api-tests-pool-bad-id", "local": {}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'id'].description" == "must be a valid uuid"

# inspecting an unknown pool by name answers not found
POST {{northbound}}/northbound.PoolService/InspectPool
Content-Type: application/json
{"identifier": "api-tests-no-such-pool"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "pool not found"

# inspecting an unknown pool by id answers not found
POST {{northbound}}/northbound.PoolService/InspectPool
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "pool not found"

# inspecting a pool with an empty identifier names the identifier
POST {{northbound}}/northbound.PoolService/InspectPool
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# a request with an unknown field is refused, naming the field
POST {{northbound}}/northbound.PoolService/InspectPool
Content-Type: application/json
{"id": "{{pool_id}}"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "unknown field \"id\""

# deleting an unknown pool answers not found
POST {{northbound}}/northbound.PoolService/DeletePool
Content-Type: application/json
{"identifier": "api-tests-no-such-pool"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "pool not found"

# deleting a pool with an empty identifier names the identifier
POST {{northbound}}/northbound.PoolService/DeletePool
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# deleting a pool succeeds
POST {{northbound}}/northbound.PoolService/DeletePool
Content-Type: application/json
{"identifier": "{{pool_id}}"}
HTTP 200

# a deleted pool is gone once the reconciler has removed it
POST {{northbound}}/northbound.PoolService/InspectPool
Content-Type: application/json
[Options]
retry: 20
retry-interval: 250ms
{"identifier": "{{pool_id}}"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
