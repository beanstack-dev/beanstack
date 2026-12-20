# creating a microvm answers an empty response
POST {{management}}/agent.MicroVmService/CreateMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b1", "image": "debian", "kernel": "kernel", "initMode": "INIT_MODE_IMAGE", "serialNumber": "serial", "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"}}
HTTP 200
[Asserts]
body == "{}"

# getting a microvm that was created answers its placement and state
POST {{management}}/agent.MicroVmService/GetMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b1"}
HTTP 200
[Asserts]
jsonpath "$.placementStatus" matches /^VM_PLACEMENT_STATUS_(PENDING|PLACED|FAILED)$/
jsonpath "$.state" == "INSTANCE_STATE_STOPPED"

# listing the instance states answers the state of a microvm that was created
POST {{management}}/agent.NodeService/ListInstanceStates
Content-Type: application/json
{}
HTTP 200
[Asserts]
jsonpath "$.states[?(@.instanceId=='00000000-0000-4000-8000-0000000000b1')].state" == "INSTANCE_STATE_STOPPED"

# creating a microvm with a taken id answers already exists
POST {{management}}/agent.MicroVmService/CreateMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b1", "image": "debian", "kernel": "kernel", "initMode": "INIT_MODE_IMAGE", "serialNumber": "serial", "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"}}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"

# creating a microvm without an init mode answers invalid argument
POST {{management}}/agent.MicroVmService/CreateMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b2", "image": "debian", "kernel": "kernel"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# creating a microvm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.MicroVmService/CreateMicroVM
Content-Type: application/json
{"microVmId": "not-a-uuid", "image": "debian", "kernel": "kernel", "initMode": "INIT_MODE_IMAGE", "serialNumber": "serial", "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# getting a microvm that does not exist answers not found
POST {{management}}/agent.MicroVmService/GetMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000ff"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

# getting a microvm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.MicroVmService/GetMicroVM
Content-Type: application/json
{"microVmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# starting a microvm while the microvm manager is not running answers unavailable
POST {{management}}/agent.MicroVmService/StartMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# stoping a microvm while the microvm manager is not running answers unavailable
POST {{management}}/agent.MicroVmService/StopMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# restarting a microvm while the microvm manager is not running answers unavailable
POST {{management}}/agent.MicroVmService/RestartMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"

# deleteing a microvm while the microvm manager is not running answers unavailable
POST {{management}}/agent.MicroVmService/DeleteMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b1"}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"


# modifying a microvm answers unimplemented
POST {{management}}/agent.MicroVmService/ModifyMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b1"}
HTTP 501
[Asserts]
jsonpath "$.code" == "unimplemented"

# creating a microvm without an init mode names the init mode
POST {{management}}/agent.MicroVmService/CreateMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b9", "image": "debian", "kernel": "kernel", "serialNumber": "serial", "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'init_mode'].description" == "must be specified"

# starting a microvm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.MicroVmService/StartMicroVM
Content-Type: application/json
{"microVmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'micro_vm_id'].description" == "must be a valid uuid"

# stopping a microvm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.MicroVmService/StopMicroVM
Content-Type: application/json
{"microVmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'micro_vm_id'].description" == "must be a valid uuid"

# restarting a microvm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.MicroVmService/RestartMicroVM
Content-Type: application/json
{"microVmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'micro_vm_id'].description" == "must be a valid uuid"

# deleting a microvm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.MicroVmService/DeleteMicroVM
Content-Type: application/json
{"microVmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'micro_vm_id'].description" == "must be a valid uuid"

# modifying a microvm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.MicroVmService/ModifyMicroVM
Content-Type: application/json
{"microVmId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'micro_vm_id'].description" == "must be a valid uuid"

# opening the serial console of a microvm with an id that is not a uuid answers invalid argument
POST {{management}}/agent.MicroVmService/OpenSerialConsole
Content-Type: application/json
{"instanceId": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'instance_id'].description" == "must be a valid uuid"

# starting a microvm with a volume while the storage manager is not running answers unavailable
POST {{management}}/agent.MicroVmService/StartMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b1", "volumes": [{"volumeId": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "content": "VOLUME_CONTENT_BLOCK", "local": {}}]}
HTTP 503
[Asserts]
jsonpath "$.code" == "unavailable"
