GUEST_SSH_USER="beanstack"

ensure_guest_ssh_key() {
  if [[ ! -f "$BATS_FILE_TMPDIR/guest_key" ]]; then
    ssh-keygen -q -t ed25519 -N '' -f "$BATS_FILE_TMPDIR/guest_key"
  fi
}

unique_guest_subnet_prefix() {
  echo "10.$(( (RANDOM % 200) + 40 )).$(( RANDOM % 256 ))"
}

sshable_vm_spec_yaml() {
  local name="$1" image="$2" network_id="$3" subnet_prefix="$4"
  local pubkey
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")
  cat <<EOF
kind: vm
name: ${name}
arch: x86_64
image: ${image}
resources:
  cpu: 1
  memory: 512M
  disk: 8G
networks:
  - id: ${network_id}
    addresses:
      - ${subnet_prefix}.10
vm:
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: ${GUEST_SSH_USER}
          shell: /bin/bash
          ssh_authorized_keys:
            - ${pubkey}
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "en*"
          addresses:
            - ${subnet_prefix}.10/24
          routes:
            - to: default
              via: ${subnet_prefix}.1
EOF
}

sshable_microvm_spec_yaml() {
  local name="$1" image="$2" kernel="$3" network_id="$4" subnet_prefix="$5"
  local pubkey
  pubkey=$(cat "$BATS_FILE_TMPDIR/guest_key.pub")
  cat <<EOF
kind: microvm
name: ${name}
arch: x86_64
image: ${image}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${network_id}
    addresses:
      - ${subnet_prefix}.10
microvm:
  kernel: ${kernel}
  cloudInit:
    metadata: |
      instance-id: ${name}
    user: |
      #cloud-config
      users:
        - name: ${GUEST_SSH_USER}
          shell: /bin/sh
          ssh_authorized_keys:
            - ${pubkey}
      write_files:
        - path: /etc/beanstack-write-files
          content: "written by cloud-init"
          permissions: "0640"
      runcmd:
        - cd /var/log
        - date +%s > runcmd-stamp
        - sync
    network: |
      version: 2
      ethernets:
        primary:
          match:
            name: "eth*"
          addresses:
            - ${subnet_prefix}.10/24
          routes:
            - to: default
              via: ${subnet_prefix}.1
          nameservers:
            addresses: [1.1.1.1]
EOF
}

guest_ssh() {
  local address="$1"
  shift
  ssh -i "$BATS_FILE_TMPDIR/guest_key" \
    -o StrictHostKeyChecking=no \
    -o UserKnownHostsFile=/dev/null \
    -o BatchMode=yes \
    -o ConnectTimeout=3 \
    -o LogLevel=ERROR \
    "${GUEST_SSH_USER}@${address}" "$@"
}

guest_root_ssh() {
  local address="$1"
  shift
  ssh -i "$BATS_FILE_TMPDIR/guest_key" \
    -o StrictHostKeyChecking=no \
    -o UserKnownHostsFile=/dev/null \
    -o BatchMode=yes \
    -o ConnectTimeout=3 \
    -o LogLevel=ERROR \
    "root@${address}" "$@"
}

wait_for_guest_ssh() {
  local address="$1" timeout="${2:-180}"
  local waited=0

  while true; do
    if guest_ssh "$address" true 2>/dev/null; then
      return 0
    fi

    if (( waited >= timeout )); then
      echo "timed out waiting for ssh to guest $address" >&2
      return 1
    fi

    sleep 3
    waited=$((waited + 3))
  done
}

wait_for_guest_root_ssh() {
  local address="$1" timeout="${2:-180}"
  local waited=0

  while true; do
    if guest_root_ssh "$address" true 2>/dev/null; then
      return 0
    fi

    if (( waited >= timeout )); then
      echo "timed out waiting for root ssh to guest $address" >&2
      return 1
    fi

    sleep 3
    waited=$((waited + 3))
  done
}
