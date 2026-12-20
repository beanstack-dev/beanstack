# creating a container answers an empty response
POST {{management}}/agent.ContainerService/CreateContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000c1", "image": "debian", "serialNumber": "serial", "hostname": "web", "process": {"args": ["/bin/true"]}}
HTTP 200
[Asserts]
body == "{}"

# getting a container that was created answers its placement and state
POST {{management}}/agent.ContainerService/GetContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000c1"}
HTTP 200
[Asserts]
jsonpath "$.placementStatus" matches /^VM_PLACEMENT_STATUS_(PENDING|PLACED|FAILED)$/
jsonpath "$.state" == "INSTANCE_STATE_STOPPED"

# listing the instance states answers the state of a container that was created
POST {{management}}/agent.NodeService/ListInstanceStates
Content-Type: application/json
{}
HTTP 200
[Asserts]
jsonpath "$.states[?(@.instanceId=='00000000-0000-4000-8000-0000000000c1')].state" == "INSTANCE_STATE_STOPPED"

# creating a container with a taken id answers already exists
POST {{management}}/agent.ContainerService/CreateContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000c1", "image": "debian", "serialNumber": "serial"}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"

# creating a container with an id that is not a uuid answers invalid argument
POST {{management}}/agent.ContainerService/CreateContainer
Content-Type: application/json
{"containerId": "not-a-uuid", "image": "debian", "serialNumber": "serial"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# getting a container that does not exist answers not found
POST {{management}}/agent.ContainerService/GetContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000ff"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

# getting a container with an id that is not a uuid answers invalid argument
POST {{management}}/agent.ContainerService/GetContainer
Content-Type: application/json
{"containerId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# starting a container while the container manager is not running answers unavailable
POST {{management}}/agent.ContainerService/StartContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000c1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# stoping a container while the container manager is not running answers unavailable
POST {{management}}/agent.ContainerService/StopContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000c1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# restarting a container while the container manager is not running answers unavailable
POST {{management}}/agent.ContainerService/RestartContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000c1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# deleteing a container while the container manager is not running answers unavailable
POST {{management}}/agent.ContainerService/DeleteContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000c1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"


# modifying a container answers unimplemented
POST {{management}}/agent.ContainerService/ModifyContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000c1"}
HTTP 501
[Asserts]
jsonpath "$.code" == "unimplemented"

# creating a container without an image names the image
POST {{management}}/agent.ContainerService/CreateContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000c9", "serialNumber": "serial"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'image'].description" == "must not be empty"

# starting a container with an id that is not a uuid answers invalid argument
POST {{management}}/agent.ContainerService/StartContainer
Content-Type: application/json
{"containerId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'container_id'].description" == "must be a valid uuid"

# stopping a container with an id that is not a uuid answers invalid argument
POST {{management}}/agent.ContainerService/StopContainer
Content-Type: application/json
{"containerId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'container_id'].description" == "must be a valid uuid"

# restarting a container with an id that is not a uuid answers invalid argument
POST {{management}}/agent.ContainerService/RestartContainer
Content-Type: application/json
{"containerId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'container_id'].description" == "must be a valid uuid"

# deleting a container with an id that is not a uuid answers invalid argument
POST {{management}}/agent.ContainerService/DeleteContainer
Content-Type: application/json
{"containerId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'container_id'].description" == "must be a valid uuid"

# modifying a container with an id that is not a uuid answers invalid argument
POST {{management}}/agent.ContainerService/ModifyContainer
Content-Type: application/json
{"containerId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'container_id'].description" == "must be a valid uuid"

# opening the serial console of a container with an id that is not a uuid answers invalid argument
POST {{management}}/agent.ContainerService/OpenSerialConsole
Content-Type: application/json
{"instanceId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'instance_id'].description" == "must be a valid uuid"

# starting a container with a volume while the storage manager is not running answers unavailable
POST {{management}}/agent.ContainerService/StartContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000c1", "volumes": [{"volumeId": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "content": "VOLUME_CONTENT_FILESYSTEM", "destination": "/data", "local": {}}]}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"
