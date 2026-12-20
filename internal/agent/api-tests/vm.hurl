# creating a vm answers an empty response
POST {{management}}/agent.VmService/CreateVM
Content-Type: application/json
{
  "vmId": "00000000-0000-4000-8000-0000000000a1",
  "image": "debian",
  "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"},
  "cloudInit": {"meta": "meta", "vendor": "vendor", "user": "user", "network": "network"},
  "serialNumber": "serial-a1"
}
HTTP 200
[Asserts]
body == "{}"

# getting a created vm answers its placement and state
POST {{management}}/agent.VmService/GetVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a1"}
HTTP 200
[Asserts]
jsonpath "$.placementStatus" matches /^VM_PLACEMENT_STATUS_(PENDING|PLACED|FAILED)$/
jsonpath "$.state" == "INSTANCE_STATE_STOPPED"

# listing the instance states answers the state of a created vm
POST {{management}}/agent.NodeService/ListInstanceStates
Content-Type: application/json
{}
HTTP 200
[Asserts]
jsonpath "$.states[?(@.instanceId=='00000000-0000-4000-8000-0000000000a1')].state" == "INSTANCE_STATE_STOPPED"

# creating a vm with a taken id answers already exists
POST {{management}}/agent.VmService/CreateVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a1", "image": "debian", "serialNumber": "serial", "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"}}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"

# creating a vm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.VmService/CreateVM
Content-Type: application/json
{"vmId": "not-a-uuid", "image": "debian", "serialNumber": "serial", "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# getting a vm that does not exist answers not found
POST {{management}}/agent.VmService/GetVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000ff"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

# getting a vm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.VmService/GetVM
Content-Type: application/json
{"vmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# starting a vm while the qemu manager is not running answers unavailable
POST {{management}}/agent.VmService/StartVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# stopping a vm while the qemu manager is not running answers unavailable
POST {{management}}/agent.VmService/StopVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# restarting a vm while the qemu manager is not running answers unavailable
POST {{management}}/agent.VmService/RestartVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# deleting a vm while the qemu manager is not running answers unavailable
POST {{management}}/agent.VmService/DeleteVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# a vm whose delete failed is still there
POST {{management}}/agent.VmService/GetVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a1"}
HTTP 200


# modifying a vm answers unimplemented
POST {{management}}/agent.VmService/ModifyVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a1"}
HTTP 501
[Asserts]
jsonpath "$.code" == "unimplemented"

# creating a vm without anything lists every missing field
POST {{management}}/agent.VmService/CreateVM
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'vm_id'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'image'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'serial_number'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'machine_spec.cpu_cores'].description" == "must be greater than 0"

# creating a vm names an id that is not a uuid
POST {{management}}/agent.VmService/CreateVM
Content-Type: application/json
{"vmId": "not-a-uuid", "image": "debian", "serialNumber": "serial", "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'vm_id'].description" == "must be a valid uuid"

# getting a vm without an id names the id
POST {{management}}/agent.VmService/GetVM
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'vm_id'].description" == "must not be empty"

# starting a vm with a volume that has no driver names the volume
POST {{management}}/agent.VmService/StartVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a1", "volumes": [{"volumeId": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "content": "VOLUME_CONTENT_BLOCK"}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'volumes[0].driver'].description" == "must be set"

# starting a vm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.VmService/StartVM
Content-Type: application/json
{"vmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'vm_id'].description" == "must be a valid uuid"

# stopping a vm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.VmService/StopVM
Content-Type: application/json
{"vmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'vm_id'].description" == "must be a valid uuid"

# restarting a vm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.VmService/RestartVM
Content-Type: application/json
{"vmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'vm_id'].description" == "must be a valid uuid"

# deleting a vm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.VmService/DeleteVM
Content-Type: application/json
{"vmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'vm_id'].description" == "must be a valid uuid"

# modifying a vm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.VmService/ModifyVM
Content-Type: application/json
{"vmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'vm_id'].description" == "must be a valid uuid"

# opening the serial console of a vm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.VmService/OpenSerialConsole
Content-Type: application/json
{"instanceId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'instance_id'].description" == "must be a valid uuid"

# starting a vm with a volume while the storage manager is not running answers unavailable
POST {{management}}/agent.VmService/StartVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a1", "volumes": [{"volumeId": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "content": "VOLUME_CONTENT_BLOCK", "local": {}}]}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"
