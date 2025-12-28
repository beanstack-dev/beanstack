//go:build ignore

#include <linux/bpf.h>
#include <bpf/bpf_helpers.h>

// count_packets atomically increases a packet counter on every invocation.
SEC("xdp")
int passthrough(struct xdp_md* ctx) {
    return XDP_PASS;
}

char __license[] SEC("license") = "Dual MIT/GPL";