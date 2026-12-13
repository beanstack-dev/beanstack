# creating the pool the volumes live in succeeds
POST {{northbound}}/northbound.PoolService/CreatePool
Content-Type: application/json
{"name": "api-tests-volume-pool", "local": {}}
HTTP 200

# the pool becomes ready
POST {{northbound}}/northbound.PoolService/InspectPool
Content-Type: application/json
[Options]
retry: 20
retry-interval: 250ms
{"identifier": "api-tests-volume-pool"}
HTTP 200
[Asserts]
jsonpath "$.status" == "POOL_STATUS_READY"

# creating a volume in a node-local pool on a cluster without nodes answers failed precondition
POST {{northbound}}/northbound.VolumeService/CreateVolume
Content-Type: application/json
{"name": "api-tests-volume", "pool": "api-tests-volume-pool", "sizeBytes": "1073741824", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 400
[Asserts]
jsonpath "$.code" == "failed_precondition"
jsonpath "$.message" == "the cluster has no node to place a node-local volume on"

# creating a volume on an unknown node answers node not found
POST {{northbound}}/northbound.VolumeService/CreateVolume
Content-Type: application/json
{"name": "api-tests-volume", "pool": "api-tests-volume-pool", "sizeBytes": "1073741824", "content": "VOLUME_CONTENT_BLOCK", "node": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "node not found"

# creating a volume in an unknown pool answers pool not found
POST {{northbound}}/northbound.VolumeService/CreateVolume
Content-Type: application/json
{"name": "api-tests-volume", "pool": "api-tests-no-such-pool", "sizeBytes": "1073741824", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "pool not found"

# creating a volume without a pool, size or content names each missing field
POST {{northbound}}/northbound.VolumeService/CreateVolume
Content-Type: application/json
{"name": "api-tests-volume"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'pool'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'size_bytes'].description" == "must be greater than 0"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'content'].description" == "must be specified"

# creating a volume with an unknown content names the content
POST {{northbound}}/northbound.VolumeService/CreateVolume
Content-Type: application/json
{"name": "api-tests-volume", "pool": "api-tests-volume-pool", "sizeBytes": "1073741824", "content": 99}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'content'].description" == "must be a known volume content"

# creating a volume larger than 8 EiB names the size
POST {{northbound}}/northbound.VolumeService/CreateVolume
Content-Type: application/json
{"name": "api-tests-volume", "pool": "api-tests-volume-pool", "sizeBytes": "9223372036854775808", "content": "VOLUME_CONTENT_FILESYSTEM"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'size_bytes'].description" == "must be at most 8 EiB"

# creating a block volume with a size that is not a multiple of 4096 names the size
POST {{northbound}}/northbound.VolumeService/CreateVolume
Content-Type: application/json
{"name": "api-tests-volume", "pool": "api-tests-volume-pool", "sizeBytes": "1000000000", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'size_bytes'].description" == "must be a multiple of 4096 for block volumes, decimal sizes like 1G are not, use binary units like 1Gi"

# creating a volume with a serial longer than 20 bytes names the serial
POST {{northbound}}/northbound.VolumeService/CreateVolume
Content-Type: application/json
{"name": "api-tests-volume", "pool": "api-tests-volume-pool", "sizeBytes": "1073741824", "content": "VOLUME_CONTENT_BLOCK", "serial": "012345678901234567890"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'serial'].description" == "must be at most 20 bytes, the virtio-blk serial limit"

# creating a volume with an id that is not a uuid names the id
POST {{northbound}}/northbound.VolumeService/CreateVolume
Content-Type: application/json
{"name": "api-tests-volume", "pool": "api-tests-volume-pool", "sizeBytes": "1073741824", "content": "VOLUME_CONTENT_BLOCK", "id": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'id'].description" == "must be a valid uuid"

# creating a volume named after another uuid names the name
POST {{northbound}}/northbound.VolumeService/CreateVolume
Content-Type: application/json
{"name": "5b0c1d1e-0000-4000-8000-000000000000", "pool": "api-tests-volume-pool", "sizeBytes": "1073741824", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'name'].description" == "must not be a uuid other than id"

# a request with an unknown field is refused, naming the field
POST {{northbound}}/northbound.VolumeService/InspectVolume
Content-Type: application/json
{"id": "api-tests-volume"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "unknown field \"id\""

# inspecting an unknown volume by name answers volume not found
POST {{northbound}}/northbound.VolumeService/InspectVolume
Content-Type: application/json
{"identifier": "api-tests-no-such-volume"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "volume not found"

# inspecting an unknown volume by id answers volume not found
POST {{northbound}}/northbound.VolumeService/InspectVolume
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "volume not found"

# inspecting a volume with an empty identifier names the identifier
POST {{northbound}}/northbound.VolumeService/InspectVolume
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# attaching without a volume or an instance names both
POST {{northbound}}/northbound.VolumeService/AttachVolume
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'volume'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'instance'].description" == "must not be empty"

# attaching an unknown volume answers volume not found
POST {{northbound}}/northbound.VolumeService/AttachVolume
Content-Type: application/json
{"volume": "api-tests-no-such-volume", "instance": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "volume not found"

# detaching without a volume names the volume
POST {{northbound}}/northbound.VolumeService/DetachVolume
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'volume'].description" == "must not be empty"

# detaching an unknown volume answers volume not found
POST {{northbound}}/northbound.VolumeService/DetachVolume
Content-Type: application/json
{"volume": "api-tests-no-such-volume"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "volume not found"

# deleting an unknown volume answers volume not found
POST {{northbound}}/northbound.VolumeService/DeleteVolume
Content-Type: application/json
{"identifier": "api-tests-no-such-volume"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "volume not found"

# deleting a volume with an empty identifier names the identifier
POST {{northbound}}/northbound.VolumeService/DeleteVolume
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# deleting the pool succeeds
POST {{northbound}}/northbound.PoolService/DeletePool
Content-Type: application/json
{"identifier": "api-tests-volume-pool"}
HTTP 200
