//go:build ignore

#include <linux/bpf.h>
#include <linux/pkt_cls.h>
#include <bpf/bpf_helpers.h>

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __type(key, __u32);
    __type(value, __u32);
    __uint(max_entries, 4096);
} relay_peers SEC(".maps");

SEC("tcx/ingress")
int relay_to_peer(struct __sk_buff *skb) {
    __u32 ifindex = skb->ifindex;

    __u32 *peer = bpf_map_lookup_elem(&relay_peers, &ifindex);
    if (peer == NULL) {
        return TCX_PASS;
    }

    return bpf_redirect(*peer, 0);
}

char __license[] SEC("license") = "Dual MIT/GPL";
