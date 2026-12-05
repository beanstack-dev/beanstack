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
  beanstack network inspect "$id" -o json 2>/dev/null | jq -r ".${field}"
}

wait_for_network_status() {
  local id="$1" want="$2" timeout="${3:-30}"
  local waited=0 status

  while true; do
    status=$(network_field "$id" status)
    if [[ "$status" == "$want" ]]; then
      return 0
    fi

    if (( waited >= timeout )); then
      echo "timed out waiting for network $id to reach status '$want' (last seen: '$status', error: '$(network_field "$id" status_error)')" >&2
      return 1
    fi

    sleep 2
    waited=$((waited + 2))
  done
}

nic_device_names() {
  ip -o link show | grep -o 'nic_[A-Za-z0-9]*' | sort -u
}

adapter_key_added_by() {
  local before="$1" after="$2"
  comm -13 <(echo "$before") <(echo "$after") | sed 's/^nic_//'
}

device_has_xdp_program() {
  ip -o link show "$1" | grep -q 'prog/xdp'
}

METADATA_V6_ADDRESS="fd00:6d65:7461::254"

ipv6_route_hex() {
  python3 -c 'import ipaddress, sys; print(ipaddress.IPv6Address(sys.argv[1]).exploded.replace(":", ""))' "$1"
}

guest_ipv6_route_device() {
  local pid="$1" address="$2" prefix_length_hex="$3"
  awk -v a="$(ipv6_route_hex "$address")" -v p="$prefix_length_hex" '($1 "") == a && ($2 "") == p { print $NF }' "/proc/${pid}/net/ipv6_route" 2>/dev/null
}

choose_v6_network() {
  V6_VLAN_ID=$(unique_vlan_id)
  V6_SUBNET=$(printf 'fd00:beef:%x::/64' "$V6_VLAN_ID")
  V6_GATEWAY=$(printf 'fd00:beef:%x::1' "$V6_VLAN_ID")
  V6_GATEWAY_DEVICE="bsgw${V6_VLAN_ID}"
}

create_v6_test_network() {
  beanstack network create \
    --name "$(unique_name it-v6)" \
    --transport vlan \
    --vlan-id "$V6_VLAN_ID" \
    --subnet "$V6_SUBNET" \
    --nat \
    -o json "$@"
}

gateway_neighbour_state() {
  local device="$1" address="$2"
  ip -6 neigh show dev "$device" 2>/dev/null | awk -v a="$address" '$1 == a { print $NF }'
}

guest_icmp6_counter() {
  local pid="$1" counter="$2"
  awk -v c="$counter" '$1 == c { print $2 }' "/proc/${pid}/net/snmp6" 2>/dev/null
}
