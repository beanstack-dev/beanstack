load 'helpers/setup'
load 'helpers/beanstack'
load 'helpers/fixtures'
load 'helpers/guest'
load 'helpers/network'
load 'helpers/vip'

setup_file() {
  ensure_fixture_rootfs > "$BATS_FILE_TMPDIR/fixture_rootfs"
  ensure_fixture_kernel > "$BATS_FILE_TMPDIR/fixture_kernel"
  ensure_guest_ssh_key
}

setup() {
  FIXTURE_ROOTFS=$(cat "$BATS_FILE_TMPDIR/fixture_rootfs")
  FIXTURE_KERNEL=$(cat "$BATS_FILE_TMPDIR/fixture_kernel")

  GUEST_SUBNET_PREFIX=$(unique_guest_subnet_prefix)
  GUEST_ADDRESS="${GUEST_SUBNET_PREFIX}.10"

  TEST_NETWORK_NAME=$(unique_name "it-guest-mvm")
  run beanstack network create --name "$TEST_NETWORK_NAME" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${GUEST_SUBNET_PREFIX}.0/24" --ipam manual -o json
  assert_success
  TEST_NETWORK_ID=$(echo "$output" | jq -r '.id')

  TEST_INSTANCE_ID=""
  DNS_NETWORK_ID=""
  GUARD_NETWORK_ID=""
  VIP_NETWORK_ID=""
  VIP_ID=""
  EXTRA_NETWORK_IDS=()
  EXTRA_INSTANCE_IDS=()
}

teardown() {
  local id
  for id in "${EXTRA_INSTANCE_IDS[@]}"; do
    beanstack instance delete "$id" --force >/dev/null 2>&1 || true
  done
  if [[ -n "$TEST_INSTANCE_ID" ]]; then
    beanstack instance delete "$TEST_INSTANCE_ID" --force >/dev/null 2>&1 || true
  fi
  if [[ -n "$VIP_ID" ]]; then
    beanstack vip delete "$VIP_ID" >/dev/null 2>&1 || true
  fi
  beanstack network delete "$TEST_NETWORK_ID" >/dev/null 2>&1 || true
  if [[ -n "$DNS_NETWORK_ID" ]]; then
    beanstack network delete "$DNS_NETWORK_ID" >/dev/null 2>&1 || true
  fi
  if [[ -n "$GUARD_NETWORK_ID" ]]; then
    beanstack network delete "$GUARD_NETWORK_ID" >/dev/null 2>&1 || true
  fi
  if [[ -n "$VIP_NETWORK_ID" ]]; then
    beanstack network delete "$VIP_NETWORK_ID" >/dev/null 2>&1 || true
  fi
  for id in "${EXTRA_NETWORK_IDS[@]}"; do
    beanstack network delete "$id" >/dev/null 2>&1 || true
  done
}

start_sshable_microvm() {
  GUEST_INSTANCE_NAME=$(unique_name it-guest-mvm)
  run create_instance_from_spec "$(sshable_microvm_spec_yaml \
    "$GUEST_INSTANCE_NAME" "$FIXTURE_ROOTFS" "$FIXTURE_KERNEL" \
    "$TEST_NETWORK_ID" "$GUEST_SUBNET_PREFIX")" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_ssh "$GUEST_ADDRESS"
}

@test "the host can ssh into a microvm and the guest resolves the gateway over the macvtap" {
  start_sshable_microvm

  run guest_ssh "$GUEST_ADDRESS" "ip neigh show ${GUEST_SUBNET_PREFIX}.1"
  assert_success
  assert_output --partial "lladdr"
}

@test "cloud-init provisions the microvm guest" {
  start_sshable_microvm

  run guest_ssh "$GUEST_ADDRESS" "id -un"
  assert_success
  assert_output "beanstack"

  run guest_ssh "$GUEST_ADDRESS" "ls -l /etc/beanstack-write-files"
  assert_success
  assert_output --partial "-rw-r-----"

  run guest_ssh "$GUEST_ADDRESS" "grep -c nameserver /etc/resolv.conf"
  assert_success
  assert_output "1"

  run guest_ssh "$GUEST_ADDRESS" "hostname"
  assert_success
  assert_output "$GUEST_INSTANCE_NAME"
}

@test "runcmd runs once per instance in a microvm guest" {
  start_sshable_microvm

  run guest_ssh "$GUEST_ADDRESS" "cat /var/log/runcmd-stamp"
  assert_success
  local first="$output"
  [ -n "$first" ]

  run beanstack instance stop "$TEST_INSTANCE_ID"
  assert_success
  wait_for_current_state "$TEST_INSTANCE_ID" "Stopped" 60

  run beanstack instance start "$TEST_INSTANCE_ID"
  assert_success
  wait_for_guest_ssh "$GUEST_ADDRESS"

  run guest_ssh "$GUEST_ADDRESS" "cat /var/log/runcmd-stamp"
  assert_success
  assert_output "$first"
}

@test "dhcp delivers the network's nameservers into the guest's resolv.conf" {
  local subnet_prefix address
  subnet_prefix=$(unique_guest_subnet_prefix)
  address="${subnet_prefix}.10"

  run beanstack network create --name "$(unique_name it-guest-dns)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${subnet_prefix}.0/24" --ipam manual --dns-nameservers 192.0.2.53,198.51.100.53 -o json
  assert_success
  DNS_NETWORK_ID=$(echo "$output" | jq -r '.id')

  run create_instance_from_spec "$(sshable_microvm_spec_yaml \
    "$(unique_name it-guest-dns)" "$FIXTURE_ROOTFS" "$FIXTURE_KERNEL" \
    "$DNS_NETWORK_ID" "$subnet_prefix")" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_ssh "$address"

  local waited=0
  while ! guest_ssh "$address" "grep -q 'nameserver 192.0.2.53' /etc/resolv.conf" 2>/dev/null; do
    if (( waited >= 60 )); then
      break
    fi
    sleep 2
    waited=$((waited + 2))
  done

  run guest_ssh "$address" "cat /etc/resolv.conf"
  assert_success
  assert_output --partial "nameserver 192.0.2.53"
  assert_output --partial "nameserver 198.51.100.53"
  refute_output --partial "nameserver 1.1.1.1"
}

@test "a guest resolves instance names through the dns endpoint" {
  start_sshable_microvm

  local image peer_name peer_address
  image=$(ensure_fixture_container_image)
  peer_name=$(unique_name it-dns-peer)
  peer_address="${GUEST_SUBNET_PREFIX}.20"

  PEER_ID=$(cat <<SPEC | beanstack instance create --spec-file - --wait -o json | jq -r '.id'
kind: container
name: ${peer_name}
arch: x86_64
image: ${image}
resources:
  cpu: 1
  memory: 256M
  disk: 1G
networks:
  - id: ${TEST_NETWORK_ID}
    addresses:
      - ${peer_address}
    aliases:
      - web
container:
  process:
    args:
      - "sleep"
      - "3600"
    cwd: /
    terminal: false
    noNewPrivileges: true
SPEC
)
  [ -n "$PEER_ID" ]

  local second_address
  second_address="${GUEST_SUBNET_PREFIX}.21"
  SECOND_ID=$(cat <<SPEC | beanstack instance create --spec-file - --wait -o json | jq -r '.id'
kind: container
name: $(unique_name it-dns-second)
arch: x86_64
image: ${image}
resources:
  cpu: 1
  memory: 256M
  disk: 1G
networks:
  - id: ${TEST_NETWORK_ID}
    addresses:
      - ${second_address}
    aliases:
      - web
container:
  process:
    args:
      - "sleep"
      - "3600"
    cwd: /
    terminal: false
    noNewPrivileges: true
SPEC
)
  [ -n "$SECOND_ID" ]

  run guest_ssh "$GUEST_ADDRESS" "nslookup ${peer_name} 169.254.169.254"
  assert_success
  assert_output --partial "$peer_address"

  run guest_ssh "$GUEST_ADDRESS" "nslookup ${peer_name}.internal 169.254.169.254"
  assert_success
  assert_output --partial "$peer_address"

  run guest_ssh "$GUEST_ADDRESS" "nslookup ${peer_name}.${TEST_NETWORK_NAME}.internal 169.254.169.254"
  assert_success
  assert_output --partial "$peer_address"

  run guest_ssh "$GUEST_ADDRESS" "nslookup web 169.254.169.254"
  assert_success
  assert_output --partial "$peer_address"
  assert_output --partial "$second_address"

  run guest_ssh "$GUEST_ADDRESS" "nslookup web.internal 169.254.169.254"
  assert_success
  assert_output --partial "$peer_address"

  run guest_ssh "$GUEST_ADDRESS" "nslookup ${peer_name}.somewhere-else.internal 169.254.169.254"
  assert_failure

  run guest_ssh "$GUEST_ADDRESS" "nslookup does-not-exist.internal 169.254.169.254"
  assert_failure

  local other_network_name stranger_name
  other_network_name=$(unique_name it-dns-other)
  stranger_name=$(unique_name it-dns-stranger)

  run beanstack network create --name "$other_network_name" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --subnet 10.222.0.0/24 -o json
  assert_success
  OTHER_NETWORK_ID=$(echo "$output" | jq -r '.id')

  STRANGER_ID=$(cat <<SPEC | beanstack instance create --spec-file - --wait -o json | jq -r '.id'
kind: container
name: ${stranger_name}
arch: x86_64
image: ${image}
resources:
  cpu: 1
  memory: 256M
  disk: 1G
networks:
  - id: ${OTHER_NETWORK_ID}
    aliases:
      - web
      - foreign-alias
container:
  process:
    args:
      - "sleep"
      - "3600"
    cwd: /
    terminal: false
    noNewPrivileges: true
SPEC
)
  [ -n "$STRANGER_ID" ]

  run guest_ssh "$GUEST_ADDRESS" "nslookup ${stranger_name} 169.254.169.254"
  assert_failure

  run guest_ssh "$GUEST_ADDRESS" "nslookup ${stranger_name}.internal 169.254.169.254"
  assert_failure

  run guest_ssh "$GUEST_ADDRESS" "nslookup ${stranger_name}.${other_network_name}.internal 169.254.169.254"
  assert_failure

  run guest_ssh "$GUEST_ADDRESS" "nslookup web 169.254.169.254"
  assert_success
  refute_output --partial "10.222.0."

  run guest_ssh "$GUEST_ADDRESS" "nslookup foreign-alias 169.254.169.254"
  assert_failure

  beanstack instance delete "$STRANGER_ID" --force >/dev/null 2>&1 || true
  beanstack instance delete "$SECOND_ID" --force >/dev/null 2>&1 || true
  beanstack instance delete "$PEER_ID" --force >/dev/null 2>&1 || true
  sleep 2
  beanstack network delete "$OTHER_NETWORK_ID" >/dev/null 2>&1 || true
}

@test "a local transport network carries a guest end to end" {
  local subnet_prefix address
  subnet_prefix=$(unique_guest_subnet_prefix)
  address="${subnet_prefix}.10"

  run beanstack network create --name "$(unique_name it-guest-local)" --transport local \
    --nat --subnet "${subnet_prefix}.0/24" --ipam manual -o json
  assert_success
  DNS_NETWORK_ID=$(echo "$output" | jq -r '.id')

  run create_instance_from_spec "$(sshable_microvm_spec_yaml \
    "$(unique_name it-guest-local)" "$FIXTURE_ROOTFS" "$FIXTURE_KERNEL" \
    "$DNS_NETWORK_ID" "$subnet_prefix")" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_ssh "$address"

  run guest_ssh "$address" "ip neigh show ${subnet_prefix}.1"
  assert_success
  assert_output --partial "lladdr"
}

@test "the guest pty follows a mid-session terminal resize" {
  start_sshable_microvm

  run python3 "$BATS_TEST_DIRNAME/helpers/pty_resize.py" \
    "$BATS_FILE_TMPDIR/guest_key" "$GUEST_SSH_USER" "$GUEST_ADDRESS"
  assert_success
}

@test "a modified network's nameservers reach the guest on the next lease" {
  local subnet_prefix address pubkey
  subnet_prefix=$(unique_guest_subnet_prefix)
  address="${subnet_prefix}.10"
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")

  run beanstack network create --name "$(unique_name it-guest-dnsmod)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${subnet_prefix}.0/24" --ipam manual --dns-nameservers 192.0.2.53 -o json
  assert_success
  DNS_NETWORK_ID=$(echo "$output" | jq -r '.id')

  local name
  name=$(unique_name it-guest-dnsmod)
  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${DNS_NETWORK_ID}
    addresses:
      - ${address}
microvm:
  kernel: ${FIXTURE_KERNEL}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: root
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth*"
          addresses:
            - ${address}/24
          routes:
            - to: default
              via: ${subnet_prefix}.1
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_root_ssh "$address"

  local waited=0
  while ! guest_root_ssh "$address" "grep -q 'nameserver 192.0.2.53' /etc/resolv.conf" 2>/dev/null; do
    if (( waited >= 60 )); then
      echo "timed out waiting for the initial nameserver in resolv.conf" >&2
      break
    fi
    sleep 2
    waited=$((waited + 2))
  done

  run beanstack network modify "$DNS_NETWORK_ID" --dns-nameservers 198.51.100.99
  assert_success
  wait_for_network_status "$DNS_NETWORK_ID" ready

  run guest_root_ssh "$address" "cat /etc/resolv.conf"
  assert_success
  refute_output --partial "nameserver 198.51.100.99"

  run guest_root_ssh "$address" "pkill -f '[-]-dhcp'"
  assert_success

  waited=0
  while ! guest_root_ssh "$address" "grep -q 'nameserver 198.51.100.99' /etc/resolv.conf" 2>/dev/null; do
    if (( waited >= 60 )); then
      break
    fi
    sleep 2
    waited=$((waited + 2))
  done

  run guest_root_ssh "$address" "cat /etc/resolv.conf"
  assert_success
  assert_output --partial "nameserver 198.51.100.99"
  refute_output --partial "nameserver 192.0.2.53"
}

@test "the dhcp client leaves foreign addresses alone" {
  local subnet_prefix address pubkey
  subnet_prefix=$(unique_guest_subnet_prefix)
  address="${subnet_prefix}.10"
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")

  run beanstack network create --name "$(unique_name it-guest-foreign)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${subnet_prefix}.0/24" --ipam manual --dns-nameservers 198.51.100.53 -o json
  assert_success
  DNS_NETWORK_ID=$(echo "$output" | jq -r '.id')

  local name
  name=$(unique_name it-guest-foreign)
  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${DNS_NETWORK_ID}
    addresses:
      - ${address}
microvm:
  kernel: ${FIXTURE_KERNEL}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: root
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth*"
          addresses:
            - ${address}/24
          routes:
            - to: default
              via: ${subnet_prefix}.1
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_root_ssh "$address"

  local waited=0
  while ! guest_root_ssh "$address" "grep -q 'nameserver 198.51.100.53' /etc/resolv.conf" 2>/dev/null; do
    if (( waited >= 60 )); then
      echo "timed out waiting for the initial nameserver in resolv.conf" >&2
      break
    fi
    sleep 2
    waited=$((waited + 2))
  done

  run guest_root_ssh "$address" "ip addr add ${subnet_prefix}.77/24 dev eth0"
  assert_success

  run guest_root_ssh "$address" "printf '' > /etc/resolv.conf"
  assert_success

  run guest_root_ssh "$address" "pkill -f '[-]-dhcp'"
  assert_success

  waited=0
  while ! guest_root_ssh "$address" "grep -q 'nameserver 198.51.100.53' /etc/resolv.conf" 2>/dev/null; do
    if (( waited >= 60 )); then
      echo "timed out waiting for the restarted dhcp client to reapply dns" >&2
      break
    fi
    sleep 2
    waited=$((waited + 2))
  done

  run guest_root_ssh "$address" "ip -o addr show eth0"
  assert_success
  assert_output --partial "${subnet_prefix}.77/24"
}

@test "the source guard drops arp from an address beanstack never allocated" {
  local guard_prefix guard_gateway guard_address spoofed name pubkey guard_iface
  guard_prefix=$(unique_guest_subnet_prefix)
  guard_gateway="${guard_prefix}.1"
  guard_address="${guard_prefix}.10"
  spoofed="${guard_prefix}.77"
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")

  run beanstack network create --name "$(unique_name it-guard)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${guard_prefix}.0/24" --ipam manual -o json
  assert_success
  GUARD_NETWORK_ID=$(echo "$output" | jq -r '.id')

  name=$(unique_name it-guard-mvm)
  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${TEST_NETWORK_ID}
    addresses:
      - ${GUEST_ADDRESS}
  - id: ${GUARD_NETWORK_ID}
    addresses:
      - ${guard_address}
microvm:
  kernel: ${FIXTURE_KERNEL}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: root
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth0"
          addresses:
            - ${GUEST_ADDRESS}/24
          routes:
            - to: default
              via: ${GUEST_SUBNET_PREFIX}.1
        guarded:
          match:
            name: "eth1"
          addresses:
            - ${guard_address}/24
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_root_ssh "$GUEST_ADDRESS"

  guard_iface=$(guest_root_ssh "$GUEST_ADDRESS" "ip -o -4 addr show | awk '\$4 ~ /^${guard_address}\\//{print \$2}'")
  [ -n "$guard_iface" ]

  run guest_root_ssh "$GUEST_ADDRESS" "ip neigh flush dev ${guard_iface}; ping -c 1 -W 2 ${guard_gateway} >/dev/null 2>&1; ip neigh show ${guard_gateway} dev ${guard_iface}"
  assert_success
  assert_output --partial "lladdr"

  run guest_root_ssh "$GUEST_ADDRESS" "ip addr del ${guard_address}/24 dev ${guard_iface}"
  assert_success

  run guest_root_ssh "$GUEST_ADDRESS" "ip addr add ${spoofed}/24 dev ${guard_iface}"
  assert_success

  run guest_root_ssh "$GUEST_ADDRESS" "ip neigh flush dev ${guard_iface}; ping -c 1 -W 2 ${guard_gateway} >/dev/null 2>&1; ip neigh show ${guard_gateway} dev ${guard_iface}"
  assert_success
  refute_output --partial "lladdr"

  run guest_root_ssh "$GUEST_ADDRESS" "ip addr del ${spoofed}/24 dev ${guard_iface}"
  assert_success

  run guest_root_ssh "$GUEST_ADDRESS" "ip addr add ${guard_address}/24 dev ${guard_iface}"
  assert_success

  run guest_root_ssh "$GUEST_ADDRESS" "ip neigh flush dev ${guard_iface}; ping -c 1 -W 2 ${guard_gateway} >/dev/null 2>&1; ip neigh show ${guard_gateway} dev ${guard_iface}"
  assert_success
  assert_output --partial "lladdr"
}

@test "a vip is usable by its holder and is never handed out as a dhcp lease" {
  local vip_prefix vip_address lease_prefix lease_address lease_network_id name pubkey vip_iface lease_iface
  vip_prefix=$(unique_guest_subnet_prefix)
  vip_address="${vip_prefix}.50"
  lease_prefix=$(unique_guest_subnet_prefix)
  lease_address="${lease_prefix}.10"
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")

  run beanstack network create --name "$(unique_name it-vip-lease)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${vip_prefix}.0/24" --ipam manual -o json
  assert_success
  VIP_NETWORK_ID=$(echo "$output" | jq -r '.id')

  run beanstack network create --name "$(unique_name it-lease-ctl)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${lease_prefix}.0/24" --ipam manual -o json
  assert_success
  lease_network_id=$(echo "$output" | jq -r '.id')
  EXTRA_NETWORK_IDS+=("$lease_network_id")

  run beanstack vip create --name "$(unique_name it-vip-lease)" --network "$VIP_NETWORK_ID" --address "$vip_address" -o json
  assert_success
  VIP_ID=$(echo "$output" | jq -r '.id')

  name=$(unique_name it-vip-lease-mvm)
  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${VIP_NETWORK_ID}
  - id: ${lease_network_id}
    addresses:
      - ${lease_address}
microvm:
  kernel: ${FIXTURE_KERNEL}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: root
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth0"
          addresses:
            - ${vip_address}/24
          routes:
            - to: default
              via: ${vip_prefix}.1
        control:
          match:
            name: "eth1"
          addresses:
            - ${lease_address}/24
SPEC
)"
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  run beanstack vip attach "$VIP_ID" "$TEST_INSTANCE_ID"
  assert_success

  run beanstack instance start "$TEST_INSTANCE_ID"
  assert_success

  wait_for_guest_root_ssh "$vip_address"

  run guest_root_ssh "$vip_address" "ip -o -4 addr show | awk '\$4 ~ /^${vip_address}\\//{print \$2}'"
  assert_success
  vip_iface="$output"
  [ -n "$vip_iface" ]

  run guest_root_ssh "$vip_address" "ip -o -4 addr show | awk '\$4 ~ /^${lease_address}\\//{print \$2}'"
  assert_success
  lease_iface="$output"
  [ -n "$lease_iface" ]

  run guest_root_ssh "$vip_address" "udhcpc -n -q -f -t 3 -T 2 -i ${lease_iface} -s /bin/true"
  assert_success
  assert_output --partial "${lease_address}"

  run guest_root_ssh "$vip_address" "udhcpc -n -q -f -t 3 -T 2 -i ${vip_iface} -s /bin/true"
  assert_failure
  assert_output --partial "no lease"
}

@test "a microvm guest claims a vip through the metadata service" {
  local claim_prefix claim_address vip_name name pubkey instance_serial
  claim_prefix=$(unique_guest_subnet_prefix)
  claim_address="${claim_prefix}.50"
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")

  run beanstack network create --name "$(unique_name it-vip-claim)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${claim_prefix}.0/24" --ipam manual -o json
  assert_success
  VIP_NETWORK_ID=$(echo "$output" | jq -r '.id')

  vip_name=$(unique_name it-vip-claim)
  run beanstack vip create --name "$vip_name" --network "$VIP_NETWORK_ID" --address "$claim_address" -o json
  assert_success
  VIP_ID=$(echo "$output" | jq -r '.id')

  name=$(unique_name it-vip-claim-mvm)
  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${VIP_NETWORK_ID}
    addresses:
      - ${claim_prefix}.10
microvm:
  kernel: ${FIXTURE_KERNEL}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: root
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth*"
          addresses:
            - ${claim_prefix}.10/24
          routes:
            - to: default
              via: ${claim_prefix}.1
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_root_ssh "${claim_prefix}.10"

  run guest_root_ssh "${claim_prefix}.10" "tr ' ' '\n' < /proc/cmdline | sed -n 's/^beanstack.serial=//p'"
  assert_success
  instance_serial="$output"
  [ -n "$instance_serial" ]

  run guest_root_ssh "${claim_prefix}.10" "wget -O- --post-data=claim http://169.254.169.254/beanstack/vip/not-the-serial/${vip_name}/claim"
  assert_failure
  assert_output --partial "403"
  assert_equal "$(vip_field "$VIP_ID" holder_instance_id)" "null"

  run guest_root_ssh "${claim_prefix}.10" "wget -O- http://169.254.169.254/beanstack/vip/${instance_serial}/${vip_name}/claim"
  assert_failure
  assert_output --partial "405"

  run guest_root_ssh "${claim_prefix}.10" "wget -O- --post-data=claim http://169.254.169.254/beanstack/vip/${instance_serial}/does-not-exist/claim"
  assert_failure
  assert_output --partial "404"

  run guest_root_ssh "${claim_prefix}.10" "wget -q -O- --post-data=claim http://169.254.169.254/beanstack/vip/${instance_serial}/${vip_name}/claim"
  assert_success
  assert_output --partial "\"address\":\"${claim_address}\""
  assert_output --partial "\"taken\":false"

  assert_equal "$(vip_field "$VIP_ID" holder_instance_id)" "$TEST_INSTANCE_ID"
  assert_equal "$(vip_field "$VIP_ID" status)" "ready"

  run guest_root_ssh "${claim_prefix}.10" "ip addr add ${claim_address}/24 dev eth0"
  assert_success

  run guest_root_ssh "${claim_prefix}.10" "ip neigh flush dev eth0; ping -c 1 -W 2 -I ${claim_address} ${claim_prefix}.1 >/dev/null 2>&1; ip neigh show ${claim_prefix}.1 dev eth0"
  assert_success
  assert_output --partial "lladdr"
}

@test "a claim takes the vip from the instance holding it" {
  local take_prefix take_address vip_name holder_name name pubkey holder_id
  take_prefix=$(unique_guest_subnet_prefix)
  take_address="${take_prefix}.50"
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")

  run beanstack network create --name "$(unique_name it-vip-take)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${take_prefix}.0/24" --ipam manual -o json
  assert_success
  VIP_NETWORK_ID=$(echo "$output" | jq -r '.id')

  vip_name=$(unique_name it-vip-take)
  run beanstack vip create --name "$vip_name" --network "$VIP_NETWORK_ID" --address "$take_address" -o json
  assert_success
  VIP_ID=$(echo "$output" | jq -r '.id')

  holder_name=$(unique_name it-vip-take-holder)
  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${holder_name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${VIP_NETWORK_ID}
    addresses:
      - ${take_prefix}.11
microvm:
  kernel: ${FIXTURE_KERNEL}
SPEC
)"
  assert_success
  holder_id=$(echo "$output" | jq -r '.id')
  EXTRA_INSTANCE_IDS+=("$holder_id")

  run beanstack vip attach "$VIP_ID" "$holder_id"
  assert_success
  assert_equal "$(vip_field "$VIP_ID" holder_instance_id)" "$holder_id"

  name=$(unique_name it-vip-take-mvm)
  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${VIP_NETWORK_ID}
    addresses:
      - ${take_prefix}.10
microvm:
  kernel: ${FIXTURE_KERNEL}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: root
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth*"
          addresses:
            - ${take_prefix}.10/24
          routes:
            - to: default
              via: ${take_prefix}.1
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_root_ssh "${take_prefix}.10"

  run guest_root_ssh "${take_prefix}.10" "tr ' ' '\n' < /proc/cmdline | sed -n 's/^beanstack.serial=//p'"
  assert_success
  instance_serial="$output"
  [ -n "$instance_serial" ]

  run guest_root_ssh "${take_prefix}.10" "wget -q -O- --post-data=claim http://169.254.169.254/beanstack/vip/${instance_serial}/${vip_name}/claim"
  assert_success
  assert_output --partial "\"taken\":true"
  assert_output --partial "\"address\":\"${take_address}\""

  assert_equal "$(vip_field "$VIP_ID" holder_instance_id)" "$TEST_INSTANCE_ID"
  assert_equal "$(vip_field "$VIP_ID" status)" "ready"
}

@test "the source guard drops ipv4 traffic from an address beanstack never allocated" {
  local guard_prefix guard_gateway guard_address spoofed name pubkey guard_iface
  guard_prefix=$(unique_guest_subnet_prefix)
  guard_gateway="${guard_prefix}.1"
  guard_address="${guard_prefix}.10"
  spoofed="${guard_prefix}.77"
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")

  run beanstack network create --name "$(unique_name it-guard4)" --transport vlan --vlan-id "$(unique_vlan_id)" \
    --nat --subnet "${guard_prefix}.0/24" --ipam manual -o json
  assert_success
  GUARD_NETWORK_ID=$(echo "$output" | jq -r '.id')

  name=$(unique_name it-guard4-mvm)
  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${TEST_NETWORK_ID}
    addresses:
      - ${GUEST_ADDRESS}
  - id: ${GUARD_NETWORK_ID}
    addresses:
      - ${guard_address}
microvm:
  kernel: ${FIXTURE_KERNEL}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: root
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth0"
          addresses:
            - ${GUEST_ADDRESS}/24
          routes:
            - to: default
              via: ${GUEST_SUBNET_PREFIX}.1
        guarded:
          match:
            name: "eth1"
          addresses:
            - ${guard_address}/24
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_root_ssh "$GUEST_ADDRESS"

  guard_iface=$(guest_root_ssh "$GUEST_ADDRESS" "ip -o -4 addr show | awk '\$4 ~ /^${guard_address}\\//{print \$2}'")
  [ -n "$guard_iface" ]

  run guest_root_ssh "$GUEST_ADDRESS" "ping -c 2 -W 2 ${guard_gateway}"
  assert_success

  run guest_root_ssh "$GUEST_ADDRESS" "ip neigh show ${guard_gateway} dev ${guard_iface}"
  assert_success
  assert_output --partial "lladdr"

  run guest_root_ssh "$GUEST_ADDRESS" "ip addr add ${spoofed}/24 dev ${guard_iface}"
  assert_success

  run guest_root_ssh "$GUEST_ADDRESS" "ping -c 2 -W 2 -I ${spoofed} ${guard_gateway}"
  assert_failure

  run guest_root_ssh "$GUEST_ADDRESS" "ping -c 2 -W 2 -I ${guard_address} ${guard_gateway}"
  assert_success
}

@test "the source guard drops ipv6 traffic from an address beanstack never allocated" {
  local guard_vlan guard_prefix guard_gateway guard_address spoofed name pubkey guard_iface
  guard_vlan=$(unique_vlan_id)
  guard_prefix=$(printf 'fd00:cafe:%x' "$guard_vlan")
  guard_gateway="${guard_prefix}::1"
  guard_address="${guard_prefix}::10"
  spoofed="${guard_prefix}::77"
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")

  run beanstack network create --name "$(unique_name it-guard6)" --transport vlan --vlan-id "$guard_vlan" \
    --nat --subnet "${guard_prefix}::/64" --ipam manual -o json
  assert_success
  GUARD_NETWORK_ID=$(echo "$output" | jq -r '.id')

  name=$(unique_name it-guard6-mvm)
  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${TEST_NETWORK_ID}
    addresses:
      - ${GUEST_ADDRESS}
  - id: ${GUARD_NETWORK_ID}
    addresses:
      - ${guard_address}
microvm:
  kernel: ${FIXTURE_KERNEL}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: root
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth0"
          addresses:
            - ${GUEST_ADDRESS}/24
          routes:
            - to: default
              via: ${GUEST_SUBNET_PREFIX}.1
        guarded:
          match:
            name: "eth1"
          addresses:
            - ${guard_address}/64
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_root_ssh "$GUEST_ADDRESS"

  guard_iface=$(guest_root_ssh "$GUEST_ADDRESS" "ip -o -6 addr show | awk '\$4 ~ /^${guard_address}\\//{print \$2}'")
  [ -n "$guard_iface" ]

  guest_root_ssh "$GUEST_ADDRESS" "ping -c 1 -W 3 ${guard_gateway}" >/dev/null 2>&1 || true

  run guest_root_ssh "$GUEST_ADDRESS" "ping -c 2 -W 3 ${guard_gateway}"
  assert_success

  run guest_root_ssh "$GUEST_ADDRESS" "ip -6 neigh show ${guard_gateway} dev ${guard_iface}"
  assert_success
  assert_output --partial "lladdr"

  run guest_root_ssh "$GUEST_ADDRESS" "ip addr del ${guard_address}/64 dev ${guard_iface} && ip addr add ${spoofed}/64 dev ${guard_iface}"
  assert_success

  run guest_root_ssh "$GUEST_ADDRESS" "ping -c 2 -W 3 ${guard_gateway}"
  assert_failure

  run guest_root_ssh "$GUEST_ADDRESS" "ip addr del ${spoofed}/64 dev ${guard_iface} && ip addr add ${guard_address}/64 dev ${guard_iface}"
  assert_success

  guest_root_ssh "$GUEST_ADDRESS" "ip -6 neigh flush dev ${guard_iface}; ping -c 1 -W 3 ${guard_gateway}" >/dev/null 2>&1 || true

  run guest_root_ssh "$GUEST_ADDRESS" "ping -c 2 -W 3 ${guard_gateway}"
  assert_success
}

wait_for_guest_default_route6() {
  local address="$1" timeout="${2:-60}"
  local waited=0

  while true; do
    if guest_root_ssh "$address" "ip -6 route show default" 2>/dev/null | grep -q "fe80::"; then
      return 0
    fi

    if (( waited >= timeout )); then
      echo "timed out waiting for an ipv6 default route in guest $address" >&2
      return 1
    fi

    sleep 3
    waited=$((waited + 3))
  done
}

start_advertised_guest() {
  local prefix="$1" address="$2" name pubkey
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")
  name=$(unique_name it-ra-mvm)

  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${TEST_NETWORK_ID}
    addresses:
      - ${GUEST_ADDRESS}
  - id: ${GUARD_NETWORK_ID}
    addresses:
      - ${address}
microvm:
  kernel: ${FIXTURE_KERNEL}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: root
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth0"
          addresses:
            - ${GUEST_ADDRESS}/24
          routes:
            - to: default
              via: ${GUEST_SUBNET_PREFIX}.1
        advertised:
          match:
            name: "eth1"
          addresses:
            - ${address}/64
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_root_ssh "$GUEST_ADDRESS"
}

@test "a guest takes its ipv6 default route from the router advertisement" {
  local vlan prefix
  vlan=$(unique_vlan_id)
  prefix=$(printf 'fd00:babe:%x' "$vlan")

  run beanstack network create --name "$(unique_name it-ra)" --transport vlan --vlan-id "$vlan" \
    --nat --subnet "${prefix}::/64" --ipam manual -o json
  assert_success
  GUARD_NETWORK_ID=$(echo "$output" | jq -r '.id')

  start_advertised_guest "$prefix" "${prefix}::10"

  wait_for_guest_default_route6 "$GUEST_ADDRESS"

  run guest_root_ssh "$GUEST_ADDRESS" "ip -6 route show default"
  assert_success
  assert_output --partial "fe80::be:efff:fe00:"
}

@test "a guest does not autoconfigure an address from the advertised prefix" {
  local vlan prefix globals
  vlan=$(unique_vlan_id)
  prefix=$(printf 'fd00:babe:%x' "$vlan")

  run beanstack network create --name "$(unique_name it-ra)" --transport vlan --vlan-id "$vlan" \
    --nat --subnet "${prefix}::/64" --ipam manual -o json
  assert_success
  GUARD_NETWORK_ID=$(echo "$output" | jq -r '.id')

  start_advertised_guest "$prefix" "${prefix}::10"

  wait_for_guest_default_route6 "$GUEST_ADDRESS"

  globals=$(guest_root_ssh "$GUEST_ADDRESS" "ip -o -6 addr show dev eth1 scope global | wc -l")
  assert_equal "$globals" "1"

  run guest_root_ssh "$GUEST_ADDRESS" "ip -o -6 addr show dev eth1 scope global"
  assert_success
  assert_output --partial "${prefix}::10/64"
}

wait_for_guest_address6() {
  local ssh_address="$1" wanted="$2" timeout="${3:-90}"
  local waited=0

  while true; do
    if guest_root_ssh "$ssh_address" "ip -o -6 addr show scope global" 2>/dev/null | grep -q "${wanted}/"; then
      return 0
    fi

    if (( waited >= timeout )); then
      echo "timed out waiting for $wanted in guest $ssh_address" >&2
      return 1
    fi

    sleep 5
    waited=$((waited + 5))
  done
}

@test "a beanstack init guest gets its allocated address over dhcpv6" {
  local vlan prefix name pubkey allocated
  vlan=$(unique_vlan_id)
  prefix=$(printf 'fd00:d6cb:%x' "$vlan")
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")

  run beanstack network create --name "$(unique_name it-mvm-dhcp6)" --transport vlan --vlan-id "$vlan" \
    --nat --subnet "${prefix}::/64" -o json
  assert_success
  GUARD_NETWORK_ID=$(echo "$output" | jq -r '.id')

  name=$(unique_name it-mvm-dhcp6)
  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${TEST_NETWORK_ID}
    addresses:
      - ${GUEST_ADDRESS}
  - id: ${GUARD_NETWORK_ID}
microvm:
  kernel: ${FIXTURE_KERNEL}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: root
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth0"
          addresses:
            - ${GUEST_ADDRESS}/24
          routes:
            - to: default
              via: ${GUEST_SUBNET_PREFIX}.1
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  allocated=$(beanstack instance inspect "$TEST_INSTANCE_ID" -o json | jq -r '.networks[] | select(.id == "'"$GUARD_NETWORK_ID"'") | .addresses[0]')
  [ -n "$allocated" ]
  [ "$allocated" != "null" ]

  wait_for_guest_root_ssh "$GUEST_ADDRESS"
  wait_for_guest_address6 "$GUEST_ADDRESS" "$allocated"
}

@test "a guest on an ipv4 network takes no address from dhcpv6" {
  local name pubkey
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")
  name=$(unique_name it-mvm-v4only)

  run create_instance_from_spec "$(cat <<SPEC
kind: microvm
name: ${name}
arch: x86_64
image: ${FIXTURE_ROOTFS}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${TEST_NETWORK_ID}
    addresses:
      - ${GUEST_ADDRESS}
microvm:
  kernel: ${FIXTURE_KERNEL}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: root
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth0"
          addresses:
            - ${GUEST_ADDRESS}/24
          routes:
            - to: default
              via: ${GUEST_SUBNET_PREFIX}.1
SPEC
)" --start
  assert_success
  TEST_INSTANCE_ID=$(echo "$output" | jq -r '.id')

  wait_for_guest_root_ssh "$GUEST_ADDRESS"

  run guest_root_ssh "$GUEST_ADDRESS" "ip -o -4 addr show dev eth0"
  assert_success
  assert_output --partial "${GUEST_ADDRESS}/24"

  run guest_root_ssh "$GUEST_ADDRESS" "ip -o -6 addr show dev eth0 scope global | wc -l"
  assert_success
  assert_output "0"
}
