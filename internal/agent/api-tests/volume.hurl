# creating a volume while the volume service is not running answers unavailable
POST {{management}}/agent.VolumeService/CreateVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "sizeBytes": "1048576", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# creating a volume with an id that is not a uuid answers unknown
POST {{management}}/agent.VolumeService/CreateVolume
Content-Type: application/json
{"id": "not-a-uuid", "poolId": "00000000-0000-4000-8000-0000000000f2", "sizeBytes": "1048576", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 500
[Asserts]
jsonpath "$.code" == "unknown"

# deleting a volume while the volume service is not running answers unavailable
POST {{management}}/agent.VolumeService/DeleteVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# deleting a volume with an id that is not a uuid answers unknown
POST {{management}}/agent.VolumeService/DeleteVolume
Content-Type: application/json
{"id": "not-a-uuid", "poolId": "00000000-0000-4000-8000-0000000000f2"}
HTTP 500
[Asserts]
jsonpath "$.code" == "unknown"
