# modifying an instance answers unimplemented
POST {{northbound}}/northbound.InstanceService/ModifyInstance
Content-Type: application/json
{"identifier": "api-tests-instance"}
HTTP 501
[Asserts]
jsonpath "$.code" == "unimplemented"
jsonpath "$.message" == "modifying an instance is not supported yet"
