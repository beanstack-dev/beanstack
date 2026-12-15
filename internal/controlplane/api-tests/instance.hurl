# creating the network the instances use succeeds
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-instance-network", "vlan": {"vlanId": 3201}, "subnet": "10.243.0.0/24", "ipamMode": "IPAM_MODE_AUTO", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 200
[Captures]
network_id: jsonpath "$.id"

# creating an instance without arch, image, machine spec or details names each missing field
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'arch'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'image'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'machine_spec.cpu_cores'].description" == "must be greater than 0"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'machine_spec.ram_bytes'].description" == "must be greater than 0"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'machine_spec.disk_bytes'].description" == "must be greater than 0"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'details'].description" == "exactly one of vm_details, micro_vm_details, container_details is required"

# creating an instance with an id that is not a uuid names the id
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "id": "not-a-uuid"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'id'].description" == "must be a valid uuid"

# creating an instance named after another uuid names the name
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "5b0c1d1e-0000-4000-8000-000000000000", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'name'].description" == "must not be a uuid other than id"

# creating a microvm without a kernel names the kernel
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "microVmDetails": {}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'micro_vm_details.kernel'].description" == "must not be empty"

# creating a vm with cloud-init meta-data that is not a yaml mapping names the meta-data
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "vmDetails": {"cloudInit": {"meta": "- a list"}}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'vm_details.cloud_init.meta'].description" == "must be a yaml mapping, cloud-init meta-data is a set of keys"

# creating a microvm with cloud-init meta-data that is not a yaml mapping names the meta-data
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "microVmDetails": {"kernel": "k", "cloudInit": {"meta": "- a list"}}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'micro_vm_details.cloud_init.meta'].description" == "must be a yaml mapping, cloud-init meta-data is a set of keys"

# a network given by both id and name names the network
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "networks": [{"name": "api-tests-instance-network", "macAddress": "02:00:00:00:00:01", "id": "00000000-0000-4000-8000-000000000000"}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[0]'].description" == "must specify only one of id or name"

# a network given by neither id nor name names the network
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "networks": [{"macAddress": "02:00:00:00:00:01"}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[0]'].description" == "must specify id or name"

# the same network twice names the second
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "networks": [{"name": "api-tests-instance-network", "macAddress": "02:00:00:00:00:01"}, {"name": "api-tests-instance-network", "macAddress": "02:00:00:00:00:02"}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[1]'].description" == "duplicate network reference \"api-tests-instance-network\""

# a network without a mac address names the mac address
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "networks": [{"name": "api-tests-instance-network"}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[0].mac_address'].description" == "must not be empty"

# a network with an invalid mac address names the mac address
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "networks": [{"name": "api-tests-instance-network", "macAddress": "not-a-mac"}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[0].mac_address'].description" == "must be a valid MAC address"

# an invalid address names the address
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "networks": [{"name": "api-tests-instance-network", "macAddress": "02:00:00:00:00:01", "addresses": ["not-an-address"]}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[0].addresses[0]'].description" == "must be a valid IP address"

# the same address twice names the second
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "networks": [{"name": "api-tests-instance-network", "macAddress": "02:00:00:00:00:01", "addresses": ["10.243.0.5", "10.243.0.5"]}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[0].addresses[1]'].description" == "duplicate address \"10.243.0.5\""

# an alias that is not a dns label names the alias
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "networks": [{"name": "api-tests-instance-network", "macAddress": "02:00:00:00:00:01", "aliases": ["Not_A_Label"]}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[0].aliases[0]'].description" == "must be a dns label: lowercase letters, digits and hyphens, not at the edges, at most 63 characters"

# the same alias twice names the second
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "networks": [{"name": "api-tests-instance-network", "macAddress": "02:00:00:00:00:01", "aliases": ["web", "web"]}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[0].aliases[1]'].description" == "duplicate alias \"web\""

# creating an instance on an unknown network answers network not found
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "networks": [{"name": "api-tests-no-such-network", "macAddress": "02:00:00:00:00:01"}]}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "network not found"

# creating an instance listing one network by id and again by name answers that it lists the network twice
POST {{northbound}}/northbound.InstanceService/CreateInstance
Content-Type: application/json
{"name": "api-tests-instance", "arch": "x86_64", "image": "api-tests-no-such-image", "machineSpec": {"cpuCores": 1, "ramBytes": "536870912", "diskBytes": "1073741824"}, "containerDetails": {}, "networks": [{"id": "{{network_id}}", "macAddress": "02:00:00:00:00:01"}, {"name": "api-tests-instance-network", "macAddress": "02:00:00:00:00:02"}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "the instance lists the same network more than once"

# a request with an unknown field is refused, naming the field
POST {{northbound}}/northbound.InstanceService/InspectInstance
Content-Type: application/json
{"id": "api-tests-instance"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "unknown field \"id\""

# inspecting an unknown instance by name answers instance not found
POST {{northbound}}/northbound.InstanceService/InspectInstance
Content-Type: application/json
{"identifier": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# inspecting an unknown instance by id answers instance not found
POST {{northbound}}/northbound.InstanceService/InspectInstance
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# inspecting an instance with an empty identifier names the identifier
POST {{northbound}}/northbound.InstanceService/InspectInstance
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# getting the status of an unknown instance by name answers instance not found
POST {{northbound}}/northbound.InstanceService/GetStatus
Content-Type: application/json
{"identifier": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# getting the status of an unknown instance by id answers instance not found
POST {{northbound}}/northbound.InstanceService/GetStatus
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# getting the status of an instance with an empty identifier names the identifier
POST {{northbound}}/northbound.InstanceService/GetStatus
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# starting an unknown instance by name answers instance not found
POST {{northbound}}/northbound.InstanceService/StartInstance
Content-Type: application/json
{"identifier": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# starting an unknown instance by id answers instance not found
POST {{northbound}}/northbound.InstanceService/StartInstance
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# starting an instance with an empty identifier names the identifier
POST {{northbound}}/northbound.InstanceService/StartInstance
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# stopping an unknown instance by name answers instance not found
POST {{northbound}}/northbound.InstanceService/StopInstance
Content-Type: application/json
{"identifier": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# stopping an unknown instance by id answers instance not found
POST {{northbound}}/northbound.InstanceService/StopInstance
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# stopping an instance with an empty identifier names the identifier
POST {{northbound}}/northbound.InstanceService/StopInstance
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# restarting an unknown instance by name answers instance not found
POST {{northbound}}/northbound.InstanceService/RestartInstance
Content-Type: application/json
{"identifier": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# restarting an unknown instance by id answers instance not found
POST {{northbound}}/northbound.InstanceService/RestartInstance
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# restarting an instance with an empty identifier names the identifier
POST {{northbound}}/northbound.InstanceService/RestartInstance
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# deleting an unknown instance by name answers instance not found
POST {{northbound}}/northbound.InstanceService/DeleteInstance
Content-Type: application/json
{"identifier": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# deleting an unknown instance by id answers instance not found
POST {{northbound}}/northbound.InstanceService/DeleteInstance
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# deleting an instance with an empty identifier names the identifier
POST {{northbound}}/northbound.InstanceService/DeleteInstance
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# opening the serial console of an unknown instance by name answers instance not found
POST {{northbound}}/northbound.InstanceService/OpenSerialConsole
Content-Type: application/json
{"identifier": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# opening the serial console of an unknown instance by id answers instance not found
POST {{northbound}}/northbound.InstanceService/OpenSerialConsole
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# opening the serial console of an instance with an empty identifier names the identifier
POST {{northbound}}/northbound.InstanceService/OpenSerialConsole
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# modifying an instance answers unimplemented
POST {{northbound}}/northbound.InstanceService/ModifyInstance
Content-Type: application/json
{"identifier": "api-tests-instance"}
HTTP 501
[Asserts]
jsonpath "$.code" == "unimplemented"
jsonpath "$.message" == "modifying an instance is not supported yet"

# deleting the network succeeds
POST {{northbound}}/northbound.NetworkService/DeleteNetwork
Content-Type: application/json
{"identifier": "api-tests-instance-network"}
HTTP 200
