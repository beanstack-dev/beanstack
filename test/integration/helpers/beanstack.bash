unique_name() {
  local prefix="$1"
  printf '%s-%d-%d' "$prefix" "$(date +%s)" "$RANDOM"
}

unique_vlan_id() {
  echo $(( (RANDOM % 4000) + 10 ))
}

vm_spec_yaml() {
  local name="$1" image="$2" network_id="$3"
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
EOF
}

microvm_spec_yaml() {
  local name="$1" rootfs="$2" kernel="$3" network_id="$4"
  cat <<EOF
kind: microvm
name: ${name}
arch: x86_64
image: ${rootfs}
resources:
  cpu: 1
  memory: 512M
  disk: 4G
networks:
  - id: ${network_id}
microvm:
  kernel: ${kernel}
EOF
}

container_spec_yaml_with_networks() {
  local name="$1" image="$2" networks="$3"
  cat <<EOF
kind: container
name: ${name}
arch: x86_64
image: ${image}
resources:
  cpu: 1
  memory: 512M
  disk: 1G
networks:
${networks}
container:
  hostname: ${name}
  process:
    args:
      - /bin/sleep
      - "3600"
    cwd: /
    terminal: false
    noNewPrivileges: true
EOF
}

container_spec_yaml() {
  local name="$1" image="$2" network_id="$3"
  container_spec_yaml_with_networks "$name" "$image" "  - id: ${network_id}"
}

create_instance_from_spec() {
  local spec="$1"
  shift
  echo "$spec" | beanstack instance create --spec-file - --wait -o json "$@"
}

wait_for_current_state() {
  local id="$1" want="$2" timeout="${3:-60}"
  local waited=0 state

  while true; do
    state=$(beanstack instance status "$id" -o json | jq -r '.currentState')
    if [[ "$state" == "$want" ]]; then
      return 0
    fi

    if (( waited >= timeout )); then
      echo "timed out waiting for instance $id to reach state '$want' (last seen: '$state')" >&2
      return 1
    fi

    sleep 2
    waited=$((waited + 2))
  done
}
