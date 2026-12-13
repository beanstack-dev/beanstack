# inspecting an unknown vip answers vip not found
POST {{northbound}}/northbound.VipService/InspectVip
Content-Type: application/json
{"identifier": "api-tests-no-such-vip"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "vip not found"
