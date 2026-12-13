# creating a network without transport, ipam mode or dns mode names each missing field
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'transport'].description" == "must be specified"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'ipam_mode'].description" == "must be specified"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'dns_mode'].description" == "must be specified"

# inspecting an unknown network answers not found
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"identifier": "api-tests-no-such-network"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "network not found"

# a request with an unknown field is refused, naming the field
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"id": "api-tests-no-such-network"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "unknown field \"id\""
