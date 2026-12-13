# creating the auto network the vips live on succeeds
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-vip-auto", "vlan": {"vlanId": 3101}, "subnet": "10.241.0.0/29", "ipamMode": "IPAM_MODE_AUTO", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 200
[Captures]
auto_network_id: jsonpath "$.id"

# creating a manual network succeeds
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-vip-manual", "vlan": {"vlanId": 3102}, "subnet": "10.242.0.0/24", "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 200

# creating an unmanaged network succeeds
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-vip-unmanaged", "vlan": {"vlanId": 3103}, "ipamMode": "IPAM_MODE_UNMANAGED", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 200

# creating a vip on an auto network answers its id and the lowest free address
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip", "network": "api-tests-vip-auto"}
HTTP 200
[Captures]
vip_id: jsonpath "$.id"
[Asserts]
jsonpath "$.id" matches /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/
jsonpath "$.address" == "10.241.0.2"

# inspecting a vip by id answers its name, network, address and status
POST {{northbound}}/northbound.VipService/InspectVip
Content-Type: application/json
{"identifier": "{{vip_id}}"}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{vip_id}}"
jsonpath "$.name" == "api-tests-vip"
jsonpath "$.networkId" == "{{auto_network_id}}"
jsonpath "$.address" == "10.241.0.2"
jsonpath "$.status" == "VIP_STATUS_READY"
jsonpath "$.holderInstanceId" not exists

# inspecting a vip by name answers the same vip
POST {{northbound}}/northbound.VipService/InspectVip
Content-Type: application/json
{"identifier": "api-tests-vip"}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{vip_id}}"

# creating a vip with a requested address answers that address
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-requested", "network": "api-tests-vip-auto", "address": "10.241.0.5"}
HTTP 200
[Asserts]
jsonpath "$.address" == "10.241.0.5"

# creating a vip on an address another vip holds answers already exists
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-same-address", "network": "api-tests-vip-auto", "address": "10.241.0.5"}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "address 10.241.0.5 is already a vip on the network"

# creating a vip with a taken name answers already exists
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip", "network": "api-tests-vip-auto"}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "a vip with this name already exists"

# creating a vip outside the network's subnet answers invalid argument
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-outside", "network": "api-tests-vip-auto", "address": "10.9.9.9"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "address 10.9.9.9 is outside the network's subnet 10.241.0.0/29"

# creating a vip on the network's network address answers invalid argument
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-network", "network": "api-tests-vip-auto", "address": "10.241.0.0"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "address 10.241.0.0 is the network's network address"

# creating a vip on the network's gateway answers invalid argument
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-gateway", "network": "api-tests-vip-auto", "address": "10.241.0.1"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "address 10.241.0.1 is the network's gateway"

# creating a vip on the network's broadcast address answers invalid argument
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-broadcast", "network": "api-tests-vip-auto", "address": "10.241.0.7"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "address 10.241.0.7 is the network's broadcast address"

# filling the network's remaining addresses succeeds (1 of 3)
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-fill-0", "network": "api-tests-vip-auto"}
HTTP 200

# filling the network's remaining addresses succeeds (2 of 3)
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-fill-1", "network": "api-tests-vip-auto"}
HTTP 200

# filling the network's remaining addresses succeeds (3 of 3)
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-fill-2", "network": "api-tests-vip-auto"}
HTTP 200

# creating a vip on a full network answers resource exhausted
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-full", "network": "api-tests-vip-auto"}
HTTP 429
[Asserts]
jsonpath "$.code" == "resource_exhausted"
jsonpath "$.message" == "no free address left in subnet 10.241.0.0/29"

# creating a vip on a manual network without an address answers invalid argument
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-manual-none", "network": "api-tests-vip-manual"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "the network uses IPAM_MODE_MANUAL, an address must be supplied"

# creating a vip on a manual network with an address succeeds
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-manual", "network": "api-tests-vip-manual", "address": "10.242.0.10"}
HTTP 200
[Asserts]
jsonpath "$.address" == "10.242.0.10"

# creating a vip on an unmanaged network answers failed precondition
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-unmanaged", "network": "api-tests-vip-unmanaged"}
HTTP 400
[Asserts]
jsonpath "$.code" == "failed_precondition"
jsonpath "$.message" == "vips cannot be created on a network with IPAM_MODE_UNMANAGED"

# creating a vip on an unknown network answers network not found
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-no-network", "network": "api-tests-no-such-network"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "network not found"

# creating an external vip answers its address
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-external", "address": "203.0.113.10"}
HTTP 200
[Captures]
external_vip_id: jsonpath "$.id"
[Asserts]
jsonpath "$.address" == "203.0.113.10"

# an external vip has no network
POST {{northbound}}/northbound.VipService/InspectVip
Content-Type: application/json
{"identifier": "{{external_vip_id}}"}
HTTP 200
[Asserts]
jsonpath "$.networkId" not exists

# creating an external vip on a taken address answers already exists
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-external-2", "address": "203.0.113.10"}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "an external vip with this address already exists"

# creating an external vip without an address names the address
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-external-none"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'address'].description" == "must be set for an external vip, beanstack has no subnet to allocate from"

# creating a vip with an invalid address names the address
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-vip-bad-address", "address": "not-an-address"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'address'].description" == "must be a valid IPv4 address"

# creating a vip without a name names the name
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"network": "api-tests-vip-auto"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'name'].description" == "must not be empty"

# creating a vip named like a uuid names the name
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "5b0c1d1e-0000-4000-8000-000000000000", "network": "api-tests-vip-auto"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'name'].description" == "must not be a uuid"

# a request with an unknown field is refused, naming the field
POST {{northbound}}/northbound.VipService/InspectVip
Content-Type: application/json
{"id": "{{vip_id}}"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "unknown field \"id\""

# inspecting an unknown vip by name answers vip not found
POST {{northbound}}/northbound.VipService/InspectVip
Content-Type: application/json
{"identifier": "api-tests-no-such-vip"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "vip not found"

# inspecting an unknown vip by id answers vip not found
POST {{northbound}}/northbound.VipService/InspectVip
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "vip not found"

# inspecting a vip with an empty identifier names the identifier
POST {{northbound}}/northbound.VipService/InspectVip
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# attaching without a vip or an instance names both
POST {{northbound}}/northbound.VipService/AttachVip
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'instance'].description" == "must not be empty"

# attaching an unknown vip answers vip not found
POST {{northbound}}/northbound.VipService/AttachVip
Content-Type: application/json
{"identifier": "api-tests-no-such-vip", "instance": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "vip not found"

# attaching a vip to an unknown instance answers instance not found
POST {{northbound}}/northbound.VipService/AttachVip
Content-Type: application/json
{"identifier": "api-tests-vip", "instance": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# attaching a network-bound vip with a network answers invalid argument
POST {{northbound}}/northbound.VipService/AttachVip
Content-Type: application/json
{"identifier": "api-tests-vip", "instance": "api-tests-no-such-instance", "network": "api-tests-vip-auto"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "network applies only to external vips, this vip is bound to its network"

# detaching without a vip or an instance names both
POST {{northbound}}/northbound.VipService/DetachVip
Content-Type: application/json
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'instance'].description" == "must not be empty"

# detaching an unknown vip answers vip not found
POST {{northbound}}/northbound.VipService/DetachVip
Content-Type: application/json
{"identifier": "api-tests-no-such-vip", "instance": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "vip not found"

# detaching a vip from an unknown instance answers instance not found
POST {{northbound}}/northbound.VipService/DetachVip
Content-Type: application/json
{"identifier": "api-tests-vip", "instance": "api-tests-no-such-instance"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "instance not found"

# deleting an unknown vip answers vip not found
POST {{northbound}}/northbound.VipService/DeleteVip
Content-Type: application/json
{"identifier": "api-tests-no-such-vip"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "vip not found"

# deleting a vip with an empty identifier names the identifier
POST {{northbound}}/northbound.VipService/DeleteVip
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# deleting a vip succeeds
POST {{northbound}}/northbound.VipService/DeleteVip
Content-Type: application/json
{"identifier": "{{vip_id}}"}
HTTP 200

# a deleted vip is gone at once
POST {{northbound}}/northbound.VipService/InspectVip
Content-Type: application/json
{"identifier": "{{vip_id}}"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

# deleting api-tests-vip-requested succeeds
POST {{northbound}}/northbound.VipService/DeleteVip
Content-Type: application/json
{"identifier": "api-tests-vip-requested"}
HTTP 200

# deleting api-tests-vip-fill-0 succeeds
POST {{northbound}}/northbound.VipService/DeleteVip
Content-Type: application/json
{"identifier": "api-tests-vip-fill-0"}
HTTP 200

# deleting api-tests-vip-fill-1 succeeds
POST {{northbound}}/northbound.VipService/DeleteVip
Content-Type: application/json
{"identifier": "api-tests-vip-fill-1"}
HTTP 200

# deleting api-tests-vip-fill-2 succeeds
POST {{northbound}}/northbound.VipService/DeleteVip
Content-Type: application/json
{"identifier": "api-tests-vip-fill-2"}
HTTP 200

# deleting api-tests-vip-manual succeeds
POST {{northbound}}/northbound.VipService/DeleteVip
Content-Type: application/json
{"identifier": "api-tests-vip-manual"}
HTTP 200

# deleting api-tests-vip-external succeeds
POST {{northbound}}/northbound.VipService/DeleteVip
Content-Type: application/json
{"identifier": "api-tests-vip-external"}
HTTP 200

# deleting api-tests-vip-auto succeeds
POST {{northbound}}/northbound.NetworkService/DeleteNetwork
Content-Type: application/json
{"identifier": "api-tests-vip-auto"}
HTTP 200

# deleting api-tests-vip-manual succeeds
POST {{northbound}}/northbound.NetworkService/DeleteNetwork
Content-Type: application/json
{"identifier": "api-tests-vip-manual"}
HTTP 200

# deleting api-tests-vip-unmanaged succeeds
POST {{northbound}}/northbound.NetworkService/DeleteNetwork
Content-Type: application/json
{"identifier": "api-tests-vip-unmanaged"}
HTTP 200
