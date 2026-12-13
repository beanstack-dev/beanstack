# listing images on a cluster without images answers an empty list
POST {{northbound}}/northbound.ImagesService/ListImages
Content-Type: application/json
{}
HTTP 200
[Asserts]
jsonpath "$.images" not exists

# deleting an unknown image by name answers image not found
POST {{northbound}}/northbound.ImagesService/DeleteImage
Content-Type: application/json
{"identifier": "api-tests-no-such-image"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "image not found"

# deleting an unknown image by id answers image not found
POST {{northbound}}/northbound.ImagesService/DeleteImage
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "image not found"

# deleting an image with an empty identifier names the identifier
POST {{northbound}}/northbound.ImagesService/DeleteImage
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# a request with an unknown field is refused, naming the field
POST {{northbound}}/northbound.ImagesService/DeleteImage
Content-Type: application/json
{"id": "api-tests-no-such-image"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "unknown field \"id\""

# renaming an image answers unimplemented
POST {{northbound}}/northbound.ImagesService/RenameImage
Content-Type: application/json
{"identifier": "api-tests-no-such-image", "newName": "api-tests-renamed-image"}
HTTP 501
[Asserts]
jsonpath "$.code" == "unimplemented"
