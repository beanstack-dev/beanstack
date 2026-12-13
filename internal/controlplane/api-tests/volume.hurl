# inspecting a volume with an empty identifier names the identifier
POST {{northbound}}/northbound.VolumeService/InspectVolume
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"
