# creating the volume the other tests realize succeeds
POST {{volumeservice}}/volumeservice.VolumeService/CreateVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "sizeBytes": "1048576", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 200

# realizing a volume answers its path
POST {{storagemanager}}/storagemanager.StorageService/RealizeVolume
Content-Type: application/json
{"volumeId": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "local": {}}
HTTP 200
[Asserts]
jsonpath "$.path" endsWith "/00000000-0000-4000-8000-0000000000f2/00000000-0000-4000-8000-0000000000f1"

# realizing a volume the volume service does not have answers not found
POST {{storagemanager}}/storagemanager.StorageService/RealizeVolume
Content-Type: application/json
{"volumeId": "00000000-0000-4000-8000-0000000000f9", "poolId": "00000000-0000-4000-8000-0000000000f2", "local": {}}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "volume not found"

# releasing a volume succeeds
POST {{storagemanager}}/storagemanager.StorageService/ReleaseVolume
Content-Type: application/json
{"volumeId": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "local": {}}
HTTP 200

# realizing a volume with ids that are not uuids names both
POST {{storagemanager}}/storagemanager.StorageService/RealizeVolume
Content-Type: application/json
{"volumeId": "not-a-uuid", "poolId": "not-a-uuid", "local": {}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'volume_id'].description" == "must be a valid uuid"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'pool_id'].description" == "must be a valid uuid"

# realizing a volume without a driver names the driver
POST {{storagemanager}}/storagemanager.StorageService/RealizeVolume
Content-Type: application/json
{"volumeId": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'driver'].description" == "must be set"

# releasing a volume without ids names both
POST {{storagemanager}}/storagemanager.StorageService/ReleaseVolume
Content-Type: application/json
{"local": {}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'volume_id'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'pool_id'].description" == "must not be empty"

# releasing a volume without a driver names the driver
POST {{storagemanager}}/storagemanager.StorageService/ReleaseVolume
Content-Type: application/json
{"volumeId": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'driver'].description" == "must be set"
