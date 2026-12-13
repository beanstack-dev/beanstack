# creating a vlan network answers its id
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network", "vlan": {"vlanId": 3001}, "subnet": "10.231.0.0/24", "natEnabled": true, "ipamMode": "IPAM_MODE_AUTO", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 200
[Captures]
network_id: jsonpath "$.id"
[Asserts]
jsonpath "$.id" matches /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

# inspecting a network by id answers what it was created with
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"identifier": "{{network_id}}"}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{network_id}}"
jsonpath "$.name" == "api-tests-network"
jsonpath "$.vlan.vlanId" == 3001
jsonpath "$.subnet" == "10.231.0.0/24"
jsonpath "$.natEnabled" == true
jsonpath "$.ipamMode" == "IPAM_MODE_AUTO"
jsonpath "$.dnsMode" == "DNS_MODE_DEFAULT"
jsonpath "$.status" matches /^NETWORK_STATUS_(PENDING|READY)$/

# inspecting a network by name answers the same network
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"identifier": "api-tests-network"}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{network_id}}"

# creating a vxlan network with a vtep fdb succeeds
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-vxlan", "vxlan": {"vtep": {}}, "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 200
[Captures]
vxlan_network_id: jsonpath "$.id"

# inspecting a vxlan network answers its fdb mode
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"identifier": "{{vxlan_network_id}}"}
HTTP 200
[Asserts]
jsonpath "$.vxlan.vtep" exists

# creating a network without a name succeeds
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"vlan": {"vlanId": 3002}, "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 200
[Captures]
unnamed_network_id: jsonpath "$.id"

# a network created without a name is named after its id
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"identifier": "{{unnamed_network_id}}"}
HTTP 200
[Asserts]
jsonpath "$.name" == "{{unnamed_network_id}}"

# creating a network with a taken name answers already exists
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network", "vlan": {"vlanId": 3003}, "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "a network with this name already exists"

# creating a network with a taken id answers already exists
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"id": "{{network_id}}", "name": "api-tests-network-same-id", "vlan": {"vlanId": 3004}, "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "a network with this id already exists"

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

# creating a network with an unknown ipam mode names the ipam mode
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-bad-ipam", "vlan": {"vlanId": 3005}, "ipamMode": 99, "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'ipam_mode'].description" == "must be a known ipam mode"

# creating a network with an id that is not a uuid names the id
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"id": "not-a-uuid", "name": "api-tests-network-bad-id", "vlan": {"vlanId": 3006}, "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'id'].description" == "must be a valid uuid"

# creating a network named after another uuid names the name
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "5b0c1d1e-0000-4000-8000-000000000000", "vlan": {"vlanId": 3007}, "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'name'].description" == "must not be a uuid other than id"

# creating a vlan network with vlan id 0 names the vlan id
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-vlan-0", "vlan": {"vlanId": 0}, "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'transport.vlan.vlan_id'].description" == "must be between 1 and 4094"

# creating a vlan network with vlan id 4095 names the vlan id
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-vlan-4095", "vlan": {"vlanId": 4095}, "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'transport.vlan.vlan_id'].description" == "must be between 1 and 4094"

# creating a vxlan network without an fdb mode names the fdb
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-no-fdb", "vxlan": {}, "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'transport.vxlan.fdb'].description" == "must be specified"

# creating a local network on a cluster without nodes answers failed precondition
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-local", "local": {}, "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "failed_precondition"
jsonpath "$.message" == "the cluster has no node to place a local network on"

# creating a local network on an unknown node answers node not found
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-local-node", "local": {}, "node": "00000000-0000-4000-8000-000000000000", "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "node not found"

# creating a vlan network with a node names the node
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-vlan-node", "vlan": {"vlanId": 3015}, "node": "00000000-0000-4000-8000-000000000000", "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'node'].description" == "must be empty unless transport is local"

# creating an unmanaged network succeeds
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-unmanaged-ok", "vlan": {"vlanId": 3016}, "ipamMode": "IPAM_MODE_UNMANAGED", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 200

# switching an unmanaged network to custom dns answers failed precondition
POST {{northbound}}/northbound.NetworkService/ModifyNetwork
Content-Type: application/json
{"identifier": "api-tests-network-unmanaged-ok", "dns": {"dnsMode": "DNS_MODE_CUSTOM", "dnsNameservers": ["1.1.1.1"]}}
HTTP 400
[Asserts]
jsonpath "$.code" == "failed_precondition"
jsonpath "$.message" == "dns_mode must be DNS_MODE_DEFAULT on an unmanaged network, beanstack owns no addressing there"

# creating an auto network without a subnet names the subnet
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-auto", "vlan": {"vlanId": 3008}, "ipamMode": "IPAM_MODE_AUTO", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'subnet'].description" == "must not be empty when ipam_mode is IPAM_MODE_AUTO"

# creating a nat network without a subnet names the subnet
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-nat", "vlan": {"vlanId": 3009}, "natEnabled": true, "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'subnet'].description" == "must not be empty when nat_enabled is true"

# creating a network with an invalid subnet names the subnet
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-cidr", "vlan": {"vlanId": 3010}, "subnet": "10.0.0.0/33", "ipamMode": "IPAM_MODE_MANUAL", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'subnet'].description" == "must be a valid CIDR"

# creating an unmanaged network with a subnet and nat names both
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-unmanaged", "vlan": {"vlanId": 3011}, "subnet": "10.232.0.0/24", "natEnabled": true, "ipamMode": "IPAM_MODE_UNMANAGED", "dnsMode": "DNS_MODE_DEFAULT"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'subnet'].description" == "must be empty when ipam_mode is IPAM_MODE_UNMANAGED"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'nat_enabled'].description" == "must be false when ipam_mode is IPAM_MODE_UNMANAGED"

# creating a network with custom dns and no nameservers names the nameservers
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-dns", "vlan": {"vlanId": 3012}, "subnet": "10.233.0.0/24", "ipamMode": "IPAM_MODE_AUTO", "dnsMode": "DNS_MODE_CUSTOM"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'dns_nameservers'].description" == "must not be empty when dns_mode is DNS_MODE_CUSTOM"

# creating a network with nameservers and default dns names the nameservers
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-dns-default", "vlan": {"vlanId": 3013}, "subnet": "10.234.0.0/24", "ipamMode": "IPAM_MODE_AUTO", "dnsMode": "DNS_MODE_DEFAULT", "dnsNameservers": ["1.1.1.1"]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'dns_nameservers'].description" == "must be empty unless dns_mode is DNS_MODE_CUSTOM"

# creating a network with an invalid nameserver names that nameserver
POST {{northbound}}/northbound.NetworkService/CreateNetwork
Content-Type: application/json
{"name": "api-tests-network-dns-bad", "vlan": {"vlanId": 3014}, "subnet": "10.235.0.0/24", "ipamMode": "IPAM_MODE_AUTO", "dnsMode": "DNS_MODE_CUSTOM", "dnsNameservers": ["not-an-address"]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'dns_nameservers[0]'].description" == "must be a valid IPv4 address"

# a request with an unknown field is refused, naming the field
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"id": "{{network_id}}"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "unknown field \"id\""

# inspecting an unknown network by name answers not found
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"identifier": "api-tests-no-such-network"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "network not found"

# inspecting an unknown network by id answers not found
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"identifier": "00000000-0000-4000-8000-000000000000"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "network not found"

# inspecting a network with an empty identifier names the identifier
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# the network is ready before it is renamed
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
[Options]
retry: 20
retry-interval: 250ms
{"identifier": "{{network_id}}"}
HTTP 200
[Asserts]
jsonpath "$.status" == "NETWORK_STATUS_READY"

# renaming a network succeeds
POST {{northbound}}/northbound.NetworkService/ModifyNetwork
Content-Type: application/json
{"identifier": "{{network_id}}", "name": "api-tests-network-renamed"}
HTTP 200

# a renamed network answers its new name
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"identifier": "{{network_id}}"}
HTTP 200
[Asserts]
jsonpath "$.name" == "api-tests-network-renamed"

# the network is ready before it is switched to custom dns
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
[Options]
retry: 20
retry-interval: 250ms
{"identifier": "{{network_id}}"}
HTTP 200
[Asserts]
jsonpath "$.status" == "NETWORK_STATUS_READY"

# switching a network with a subnet to custom dns succeeds
POST {{northbound}}/northbound.NetworkService/ModifyNetwork
Content-Type: application/json
{"identifier": "{{network_id}}", "dns": {"dnsMode": "DNS_MODE_CUSTOM", "dnsNameservers": ["1.1.1.1"]}}
HTTP 200

# a network switched to custom dns answers its nameservers
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
{"identifier": "{{network_id}}"}
HTTP 200
[Asserts]
jsonpath "$.dnsMode" == "DNS_MODE_CUSTOM"
jsonpath "$.dnsNameservers[0]" == "1.1.1.1"

# switching a network without a subnet to custom dns answers failed precondition
POST {{northbound}}/northbound.NetworkService/ModifyNetwork
Content-Type: application/json
{"identifier": "{{vxlan_network_id}}", "dns": {"dnsMode": "DNS_MODE_CUSTOM", "dnsNameservers": ["1.1.1.1"]}}
HTTP 400
[Asserts]
jsonpath "$.code" == "failed_precondition"
jsonpath "$.message" == "dns_mode DNS_MODE_CUSTOM needs a network with a subnet"

# modifying a network without a change names the name
POST {{northbound}}/northbound.NetworkService/ModifyNetwork
Content-Type: application/json
{"identifier": "{{network_id}}"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'name'].description" == "at least one of name or dns must be set"

# renaming a network to an empty name names the name
POST {{northbound}}/northbound.NetworkService/ModifyNetwork
Content-Type: application/json
{"identifier": "{{network_id}}", "name": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'name'].description" == "must not be empty"

# renaming a network to a uuid names the name
POST {{northbound}}/northbound.NetworkService/ModifyNetwork
Content-Type: application/json
{"identifier": "{{network_id}}", "name": "5b0c1d1e-0000-4000-8000-000000000000"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'name'].description" == "must not be a uuid"

# the network is ready before it is renamed to a taken name
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
[Options]
retry: 20
retry-interval: 250ms
{"identifier": "{{network_id}}"}
HTTP 200
[Asserts]
jsonpath "$.status" == "NETWORK_STATUS_READY"

# renaming a network to a taken name answers already exists
POST {{northbound}}/northbound.NetworkService/ModifyNetwork
Content-Type: application/json
{"identifier": "{{network_id}}", "name": "api-tests-network-vxlan"}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "a network with this name already exists"

# modifying an unknown network answers not found
POST {{northbound}}/northbound.NetworkService/ModifyNetwork
Content-Type: application/json
{"identifier": "api-tests-no-such-network", "name": "x"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "network not found"

# modifying a network with an empty identifier names the identifier
POST {{northbound}}/northbound.NetworkService/ModifyNetwork
Content-Type: application/json
{"identifier": "", "name": "x"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# creating a vip on a network keeps the network in use
POST {{northbound}}/northbound.VipService/CreateVip
Content-Type: application/json
{"name": "api-tests-network-vip", "network": "{{network_id}}"}
HTTP 200

# deleting a network that still has a vip answers failed precondition
POST {{northbound}}/northbound.NetworkService/DeleteNetwork
Content-Type: application/json
{"identifier": "{{network_id}}"}
HTTP 400
[Asserts]
jsonpath "$.code" == "failed_precondition"
jsonpath "$.message" == "network is still in use"

# deleting the vip that kept the network in use succeeds
POST {{northbound}}/northbound.VipService/DeleteVip
Content-Type: application/json
{"identifier": "api-tests-network-vip"}
HTTP 200

# deleting an unknown network answers not found
POST {{northbound}}/northbound.NetworkService/DeleteNetwork
Content-Type: application/json
{"identifier": "api-tests-no-such-network"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "network not found"

# deleting a network with an empty identifier names the identifier
POST {{northbound}}/northbound.NetworkService/DeleteNetwork
Content-Type: application/json
{"identifier": ""}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'identifier'].description" == "must not be empty"

# the network is ready before it is deleted
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
[Options]
retry: 20
retry-interval: 250ms
{"identifier": "{{network_id}}"}
HTTP 200
[Asserts]
jsonpath "$.status" == "NETWORK_STATUS_READY"

# deleting a network succeeds
POST {{northbound}}/northbound.NetworkService/DeleteNetwork
Content-Type: application/json
{"identifier": "{{network_id}}"}
HTTP 200

# a deleted network is gone once the reconciler has removed it
POST {{northbound}}/northbound.NetworkService/InspectNetwork
Content-Type: application/json
[Options]
retry: 20
retry-interval: 250ms
{"identifier": "{{network_id}}"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
