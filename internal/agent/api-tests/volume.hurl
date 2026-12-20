# creating a volume while the volume service is not running answers unavailable
POST {{management}}/agent.VolumeService/CreateVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "sizeBytes": "1048576", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# creating a volume with an id that is not a uuid answers invalid argument
POST {{management}}/agent.VolumeService/CreateVolume
Content-Type: application/json
{"id": "not-a-uuid", "poolId": "00000000-0000-4000-8000-0000000000f2", "sizeBytes": "1048576", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# deleting a volume while the volume service is not running answers unavailable
POST {{management}}/agent.VolumeService/DeleteVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# deleting a volume with an id that is not a uuid answers invalid argument
POST {{management}}/agent.VolumeService/DeleteVolume
Content-Type: application/json
{"id": "not-a-uuid", "poolId": "00000000-0000-4000-8000-0000000000f2"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# creating a volume without a size names the size
POST {{management}}/agent.VolumeService/CreateVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f9", "poolId": "00000000-0000-4000-8000-0000000000f2", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'size_bytes'].description" == "must be greater than 0"

# deleting a volume without a pool names the pool
POST {{management}}/agent.VolumeService/DeleteVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'pool_id'].description" == "must not be empty"
