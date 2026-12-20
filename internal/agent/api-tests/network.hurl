# creating a vm with a network answers an empty response
POST {{management}}/agent.VmService/CreateVM
Content-Type: application/json
{
  "vmId": "00000000-0000-4000-8000-0000000000a2",
  "image": "debian",
  "serialNumber": "serial",
  "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"},
  "networks": [
    {
      "adapterId": "00000000-0000-4000-8000-0000000000d1",
      "adapterConfigVersion": "1",
      "networkId": "00000000-0000-4000-8000-0000000000e1",
      "macAddress": "02:00:00:00:00:01",
      "local": {"segmentId": 1},
      "natEnabled": true,
      "subnet": "10.0.0.0/24",
      "fixedAddresses": ["10.0.0.5"],
      "ipamMode": "IPAM_MODE_AUTO",
      "dnsMode": "DNS_MODE_DEFAULT",
      "configVersion": "1"
    }
  ]
}
HTTP 200
[Asserts]
body == "{}"

# creating a vm with a network that has no transport details answers invalid argument
POST {{management}}/agent.VmService/CreateVM
Content-Type: application/json
{
  "vmId": "00000000-0000-4000-8000-0000000000a3",
  "image": "debian",
  "serialNumber": "serial",
  "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"},
  "networks": [
    {
      "adapterId": "00000000-0000-4000-8000-0000000000d2",
      "networkId": "00000000-0000-4000-8000-0000000000e2",
      "macAddress": "02:00:00:00:00:02",
      "ipamMode": "IPAM_MODE_AUTO",
      "dnsMode": "DNS_MODE_DEFAULT"
    }
  ]
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[0].details'].description" == "must be set"

# creating a vm with a network that has no ipam mode answers invalid argument
POST {{management}}/agent.VmService/CreateVM
Content-Type: application/json
{
  "vmId": "00000000-0000-4000-8000-0000000000a3",
  "image": "debian",
  "serialNumber": "serial",
  "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"},
  "networks": [
    {
      "adapterId": "00000000-0000-4000-8000-0000000000d2",
      "networkId": "00000000-0000-4000-8000-0000000000e2",
      "macAddress": "02:00:00:00:00:02",
      "local": {"segmentId": 2},
      "dnsMode": "DNS_MODE_DEFAULT"
    }
  ]
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[0].ipam_mode'].description" == "must be specified"

# creating a vm with a network that has no dns mode answers invalid argument
POST {{management}}/agent.VmService/CreateVM
Content-Type: application/json
{
  "vmId": "00000000-0000-4000-8000-0000000000a3",
  "image": "debian",
  "serialNumber": "serial",
  "machineSpec": {"cpuCores": 1, "ramBytes": "1048576", "diskBytes": "1048576"},
  "networks": [
    {
      "adapterId": "00000000-0000-4000-8000-0000000000d2",
      "networkId": "00000000-0000-4000-8000-0000000000e2",
      "macAddress": "02:00:00:00:00:02",
      "local": {"segmentId": 2},
      "ipamMode": "IPAM_MODE_AUTO"
    }
  ]
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'networks[0].dns_mode'].description" == "must be specified"

# a vm whose create failed because of its network is not stored
POST {{management}}/agent.VmService/GetVM
Content-Type: application/json
{"vmId": "00000000-0000-4000-8000-0000000000a3"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

# updating a network answers an empty response
POST {{management}}/agent.NetworkService/UpdateNetwork
Content-Type: application/json
{
  "networkId": "00000000-0000-4000-8000-0000000000e1",
  "dnsMode": "DNS_MODE_CUSTOM",
  "dnsNameservers": ["10.0.0.2"],
  "configVersion": "2"
}
HTTP 200
[Asserts]
body == "{}"

# a network update is stored with its dns mode, nameservers and config version
POST {{management}}/agent.NodeService/ExecSQL
Content-Type: application/json
{"query": {"query": "select dns_mode, dns_nameservers, config_version from networks where id = '00000000-0000-4000-8000-0000000000e1'"}}
HTTP 200
[Asserts]
jsonpath "$.result.success.rows" count == 1
jsonpath "$.result.success.rows[0].row[0]" == "custom"
jsonpath "$.result.success.rows[0].row[1]" contains "10.0.0.2"
jsonpath "$.result.success.rows[0].row[2]" == "2"

# updating a network with an older config version answers an empty response and changes nothing
POST {{management}}/agent.NetworkService/UpdateNetwork
Content-Type: application/json
{
  "networkId": "00000000-0000-4000-8000-0000000000e1",
  "dnsMode": "DNS_MODE_NONE",
  "configVersion": "1"
}
HTTP 200
[Asserts]
body == "{}"

# an update with an older config version leaves the stored network as it was
POST {{management}}/agent.NodeService/ExecSQL
Content-Type: application/json
{"query": {"query": "select dns_mode, dns_nameservers, config_version from networks where id = '00000000-0000-4000-8000-0000000000e1'"}}
HTTP 200
[Asserts]
jsonpath "$.result.success.rows" count == 1
jsonpath "$.result.success.rows[0].row[0]" == "custom"
jsonpath "$.result.success.rows[0].row[1]" contains "10.0.0.2"
jsonpath "$.result.success.rows[0].row[2]" == "2"

# updating a network that is not on this node answers an empty response
POST {{management}}/agent.NetworkService/UpdateNetwork
Content-Type: application/json
{
  "networkId": "00000000-0000-4000-8000-0000000000ee",
  "dnsMode": "DNS_MODE_DEFAULT",
  "configVersion": "1"
}
HTTP 200
[Asserts]
body == "{}"

# updating a network with an id that is not a uuid answers invalid argument
POST {{management}}/agent.NetworkService/UpdateNetwork
Content-Type: application/json
{"networkId": "not-a-uuid", "dnsMode": "DNS_MODE_DEFAULT", "configVersion": "1"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# updating a network without a dns mode answers invalid argument
POST {{management}}/agent.NetworkService/UpdateNetwork
Content-Type: application/json
{"networkId": "00000000-0000-4000-8000-0000000000e1", "configVersion": "3"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# updating an adapter that does not exist answers not found
POST {{management}}/agent.NetworkService/UpdateAdapter
Content-Type: application/json
{"adapterId": "00000000-0000-4000-8000-0000000000ef", "configVersion": "1"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

# updating an adapter with an id that is not a uuid answers invalid argument
POST {{management}}/agent.NetworkService/UpdateAdapter
Content-Type: application/json
{"adapterId": "not-a-uuid", "configVersion": "1"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"

# updating an adapter with an older config version answers an empty response
POST {{management}}/agent.NetworkService/UpdateAdapter
Content-Type: application/json
{"adapterId": "00000000-0000-4000-8000-0000000000d1", "fixedAddresses": ["10.0.0.9"], "configVersion": "0"}
HTTP 200
[Asserts]
body == "{}"

# updating a network with a nameserver that is no ip address names the nameserver
POST {{management}}/agent.NetworkService/UpdateNetwork
Content-Type: application/json
{"networkId": "00000000-0000-4000-8000-0000000000e1", "dnsMode": "DNS_MODE_CUSTOM", "dnsNameservers": ["not-an-ip"], "configVersion": "9"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'dns_nameservers[0]'].description" == "must be an ip address"

# updating an adapter with an address that is no ip address names the address
POST {{management}}/agent.NetworkService/UpdateAdapter
Content-Type: application/json
{"adapterId": "00000000-0000-4000-8000-0000000000d1", "fixedAddresses": ["10.0.0"], "configVersion": "9"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" == "invalid request"
jsonpath "$.details[0].type" == "google.rpc.BadRequest"
jsonpath "$.details[0].debug.fieldViolations[?@.field == 'fixed_addresses[0]'].description" == "must be an ip address"
