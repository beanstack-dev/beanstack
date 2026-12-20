# creating a vm without anything lists every missing field
POST {{management}}/agent.VmService/CreateVM
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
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
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'vm_id'].description" == "must be a valid uuid"

# creating a microvm without an init mode names the init mode
POST {{management}}/agent.MicroVmService/CreateMicroVM
Content-Type: application/json
{"microVmId": "00000000-0000-4000-8000-0000000000b9", "image": "debian", "kernel": "kernel", "serialNumber": "serial", "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"}}
HTTP 400
[Asserts]
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'init_mode'].description" == "must be specified"

# creating a container without an image names the image
POST {{management}}/agent.ContainerService/CreateContainer
Content-Type: application/json
{"containerId": "00000000-0000-4000-8000-0000000000c9", "serialNumber": "serial"}
HTTP 400
[Asserts]
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'image'].description" == "must not be empty"

# getting a vm without an id names the id
POST {{management}}/agent.VmService/GetVM
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'vm_id'].description" == "must not be empty"

# starting a vm with a volume that has no driver names the volume
POST {{management}}/agent.VmService/StartVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a1", "volumes": [{"volumeId": "00000000-0000-4000-8000-0000000000f1", "poolId": "00000000-0000-4000-8000-0000000000f2", "content": "VOLUME_CONTENT_BLOCK"}]}
HTTP 400
[Asserts]
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'volumes[0].driver'].description" == "must be set"

# updating a network with a nameserver that is no ip address names the nameserver
POST {{management}}/agent.NetworkService/UpdateNetwork
Content-Type: application/json
{"networkId": "00000000-0000-4000-8000-0000000000e1", "dnsMode": "DNS_MODE_CUSTOM", "dnsNameservers": ["not-an-ip"], "configVersion": "9"}
HTTP 400
[Asserts]
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'dns_nameservers[0]'].description" == "must be an ip address"

# updating an adapter with an address that is no ip address names the address
POST {{management}}/agent.NetworkService/UpdateAdapter
Content-Type: application/json
{"adapterId": "00000000-0000-4000-8000-0000000000d1", "fixedAddresses": ["10.0.0"], "configVersion": "9"}
HTTP 400
[Asserts]
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'fixed_addresses[0]'].description" == "must be an ip address"

# creating a volume without a size names the size
POST {{management}}/agent.VolumeService/CreateVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f9", "poolId": "00000000-0000-4000-8000-0000000000f2", "content": "VOLUME_CONTENT_BLOCK"}
HTTP 400
[Asserts]
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'size_bytes'].description" == "must be greater than 0"

# deleting a volume without a pool names the pool
POST {{management}}/agent.VolumeService/DeleteVolume
Content-Type: application/json
{"id": "00000000-0000-4000-8000-0000000000f1"}
HTTP 400
[Asserts]
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'pool_id'].description" == "must not be empty"

# running sql without a query names the query
POST {{management}}/agent.NodeService/ExecSQL
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'query.query'].description" == "must not be empty"
