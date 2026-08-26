//go:build ignore

#include <linux/bpf.h>
#include <linux/if_ether.h>
#include <linux/pkt_cls.h>
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_endian.h>

#include "parser.h"

struct arp_response_key {
    __u32 ifindex;
    __u32 addr;
};

struct arp_response {
    __u8 mac[6];
};

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __type(key, struct arp_response_key);
    __type(value, struct arp_response);
    __uint(max_entries, 4096);
} arp_responses SEC(".maps");

static __always_inline struct arp_response * load_arp_response(__u32 ifindex, __u32 addr) {
    struct arp_response_key key = {
        .ifindex = ifindex,
        .addr = addr,
    };

    return bpf_map_lookup_elem(&arp_responses, &key);
}

static __always_inline int parse_arp_request(struct cursor *c, struct ethhdr **eth, struct arphdr **arp, struct arpdata **arpdata) {
    if (!parse_eth(c, eth)) {
        return 0;
    }

    if ((*eth)->h_proto != bpf_htons(ETH_P_ARP)) {
        return 0;
    }

    if (!parse_arp(c, arp)) {
        return 0;
    }

    if (
        (*arp)->ar_hrd != bpf_htons(1) ||
        (*arp)->ar_pro != bpf_htons(ETH_P_IP) ||
        (*arp)->ar_hln != 6 ||
        (*arp)->ar_pln != 4 ||
        (*arp)->ar_op != bpf_htons(1)
    ) {
        return 0;
    }

    return parse_arpdata(c, arpdata);
}

static __always_inline void write_arp_reply(struct ethhdr *eth, struct arphdr *arp, struct arpdata *arpdata, __u32 responder_addr, const __u8 responder_mac[6]) {
    arpdata->tpa = arpdata->spa;
    arpdata->spa = responder_addr;

    __builtin_memcpy(arpdata->tha, arpdata->sha, 6);
    __builtin_memcpy(eth->h_dest, arpdata->sha, 6);

    __builtin_memcpy(arpdata->sha, responder_mac, 6);
    __builtin_memcpy(eth->h_source, responder_mac, 6);

    arp->ar_op = bpf_htons(2);
}

SEC("xdp")
int arp_responder(struct xdp_md *ctx) {
    struct cursor c;
    cursor_from_xdp_md(&c, ctx);

    struct ethhdr *eth;
    struct arphdr *arp;
    struct arpdata *arpdata;

    if (!parse_arp_request(&c, &eth, &arp, &arpdata)) {
        return XDP_PASS;
    }

    struct arp_response *response = load_arp_response(ctx->ingress_ifindex, arpdata->tpa);
    if (response == NULL) {
        return XDP_PASS;
    }

    write_arp_reply(eth, arp, arpdata, arpdata->tpa, response->mac);

    return XDP_TX;
}

SEC("tcx/egress")
int arp_responder_egress(struct __sk_buff *skb) {
    struct cursor c;
    cursor_from_skb(&c, skb);

    struct ethhdr *eth;
    struct arphdr *arp;
    struct arpdata *arpdata;

    if (!parse_arp_request(&c, &eth, &arp, &arpdata)) {
        return TCX_PASS;
    }

    struct arp_response *response = load_arp_response(skb->ifindex, arpdata->tpa);
    if (response == NULL) {
        return TCX_PASS;
    }

    write_arp_reply(eth, arp, arpdata, arpdata->tpa, response->mac);

    return bpf_redirect(skb->ifindex, BPF_F_INGRESS);
}

char __license[] SEC("license") = "Dual MIT/GPL";
