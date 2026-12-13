# bats file_tags=parallel

load 'helpers/setup'
load 'helpers/beanstack'

setup() {
  NODE_ID=$(beanstack cluster node list -o json | jq -r '.nodes[0].id')
  [ -n "$NODE_ID" ]
}

@test "node list reports at least one node with resources" {
  run beanstack cluster node list -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.nodes | length >= 1')" "true"
  [ "$(echo "$output" | jq -r '.nodes[0].resources.cpuCount')" -gt 0 ]
}

@test "node health reports per-service status" {
  run beanstack cluster node health "$NODE_ID"
  assert_success
  assert_output --partial "SUMMARY"
}

@test "node health polls every per-node service and finds each healthy" {
  run beanstack cluster node health "$NODE_ID" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.services | keys | join(" ")')" "Agent ContainerManager Dhcp Dhcp6 Dns MetadataRelay MetadataService MicroVmManager NetworkManager QemuManager StorageManager VolumeService"
  assert_equal "$(echo "$output" | jq -r '[.services[] | select(.status != "ok") | .name] | join(" ")')" ""
  assert_equal "$(echo "$output" | jq -r '.healthStatus')" "ok"
}

@test "node health without a node id is a usage error" {
  run beanstack cluster node health
  assert_failure
  assert_output --partial "node-id is required"
}

@test "control plane sql answers a select" {
  run beanstack cluster sql --query "select 1 as one" -o json
  assert_success
  assert_equal "$(echo "$output" | jq -r '.[0].one')" "1"
}

@test "control plane sql rejects a write statement" {
  run beanstack cluster sql --query "update networks set name='x' where 1=0"
  assert_failure
  assert_output --partial "change database"
}

@test "node sql answers a select with zero rows" {
  run beanstack cluster node sql "$NODE_ID" --query "select id from containers where 1=0" -o json
  assert_success
  assert_equal "$output" "[]"
}

@test "node sql without a node id is a usage error" {
  run beanstack cluster node sql --query "select 1"
  assert_failure
  assert_output --partial "node-id is required"
}

@test "node pool list succeeds" {
  run beanstack cluster node-pool list -o json
  assert_success
}
