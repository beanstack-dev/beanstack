# creating a volume answers its path
POST {{volumeservice}}/volumeservice.VolumeService/CreateVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "sizeBytes": "1048576", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 200
[Asserts]
jsonpath "$.path" endsWith "/00000000-0000-4000-8000-0000000000f2/00000000-0000-4000-8000-0000000000f1"

# creating the same volume again succeeds
POST {{volumeservice}}/volumeservice.VolumeService/CreateVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "sizeBytes": "1048576", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 200
[Asserts]
jsonpath "$.path" endsWith "/00000000-0000-4000-8000-0000000000f2/00000000-0000-4000-8000-0000000000f1"

# creating a volume with another size answers already exists
POST {{volumeservice}}/volumeservice.VolumeService/CreateVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "sizeBytes": "2097152", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "volume already exists with another size or content"

# getting a volume answers its path
POST {{volumeservice}}/volumeservice.VolumeService/GetVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2"}
HTTP 200
[Asserts]
jsonpath "$.path" endsWith "/00000000-0000-4000-8000-0000000000f2/00000000-0000-4000-8000-0000000000f1"

# deleting a volume succeeds
POST {{volumeservice}}/volumeservice.VolumeService/DeleteVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2"}
HTTP 200

# deleting a volume that is gone succeeds
POST {{volumeservice}}/volumeservice.VolumeService/DeleteVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2"}
HTTP 200

# getting a volume that is not there answers not found
POST {{volumeservice}}/volumeservice.VolumeService/GetVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f9", "poolId": "00000000-0000-4000-8000-0000000000f2"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "volume not found"

# creating a volume without anything names every field
POST {{volumeservice}}/volumeservice.VolumeService/CreateVolume
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'id'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'pool_id'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'size_bytes'].description" == "must be greater than 0"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'content'].description" == "must be specified"

# getting a volume with ids that are not uuids names both
POST {{volumeservice}}/volumeservice.VolumeService/GetVolume
Content-Type: application/json
{"id": "x", "poolId": "x"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'id'].description" == "must be a valid uuid"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'pool_id'].description" == "must be a valid uuid"

# deleting a volume without ids names both
POST {{volumeservice}}/volumeservice.VolumeService/DeleteVolume
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'id'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'pool_id'].description" == "must not be empty"
