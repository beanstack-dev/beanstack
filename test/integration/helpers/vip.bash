vip_field() {
  local id="$1" field="$2"
  beanstack vip inspect "$id" -o json 2>/dev/null | jq -r ".${field}"
}
