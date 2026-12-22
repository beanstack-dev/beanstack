# realizing a volume while the volume service is not running answers unavailable
POST {{storagemanager}}/storagemanager.StorageService/RealizeVolume
Content-Type: application/json
{"volumeId": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "local": {}}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"
jsonpath "$.message" == "volume service unavailable"
