create_test_network() {
  beanstack network create \
    --name "$(unique_name it-ipam)" \
    --transport vlan \
    --vlan-id "$(unique_vlan_id)" \
    -o json "$@"
}

remember_network_from_output() {
  NETWORK_ID=$(echo "$1" | jq -r '.id')
  CREATED_NETWORK_IDS+=("$NETWORK_ID")
}

delete_remembered_networks() {
  local id
  for id in "${CREATED_NETWORK_IDS[@]}"; do
    beanstack network delete "$id" >/dev/null 2>&1 || true
  done
}

network_field() {
  local id="$1" field="$2"
  beanstack network list -o json | jq -r --arg id "$id" ".networks[] | select(.id == \$id) | .${field}"
}

nic_device_names() {
  ip -o link show | grep -o 'nic_[A-Za-z0-9]*' | sort -u
}

adapter_key_added_by() {
  local before="$1" after="$2"
  comm -13 <(echo "$before") <(echo "$after") | sed 's/^nic_//'
}

veth_has_xdp_program() {
  ip -o link show "vth_$1" | grep -q 'prog/xdp'
}
