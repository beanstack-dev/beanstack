POST {{northbound}}/northbound.PoolService/CreatePool
Content-Type: application/json
{"name": "api-tests-pool", "local": {}}
HTTP 200
[Captures]
pool_id: jsonpath "$.id"

POST {{northbound}}/northbound.PoolService/InspectPool
Content-Type: application/json
{"identifier": "{{pool_id}}"}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{pool_id}}"
jsonpath "$.name" == "api-tests-pool"
jsonpath "$.scope" == "POOL_SCOPE_NODE_LOCAL"

POST {{northbound}}/northbound.PoolService/CreatePool
Content-Type: application/json
{"name": "api-tests-pool", "local": {}}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "a pool with this name already exists"

POST {{northbound}}/northbound.PoolService/InspectPool
Content-Type: application/json
{"identifier": "api-tests-no-such-pool"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "pool not found"

