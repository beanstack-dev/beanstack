//go:build ignore

#include "parser.h"

#define DHCP_SERVER_PORT 67
#define DHCP_CLIENT_PORT 68

struct src_addr_key {
    __u32 ifindex;
    __u8 addr[16];
};

struct src_addr {
    __u8 present;
};

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __type(key, struct src_addr_key);
    __type(value, struct src_addr);
    __uint(max_entries, 16384);
} allowed_source_addresses SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __type(key, __u32);
    __type(value, struct src_addr);
    __uint(max_entries, 4096);
} guarded_interfaces SEC(".maps");

static __always_inline int address_allowed(__u32 ifindex, const __u8 addr[16]) {
    struct src_addr_key key = {};
    key.ifindex = ifindex;
    __builtin_memcpy(key.addr, addr, 16);

    return bpf_map_lookup_elem(&allowed_source_addresses, &key) != NULL;
}

static __always_inline int ipv4_is_dhcp_client(struct cursor *c, struct iphdr *ip) {
    if (ip->protocol != IPPROTO_UDP) {
        return 0;
    }

    struct udphdr *udp;
    if (!parse_udp(c, &udp)) {
        return 0;
    }

    return bpf_ntohs(udp->source) == DHCP_CLIENT_PORT && bpf_ntohs(udp->dest) == DHCP_SERVER_PORT;
}

static __always_inline int guard_ipv4(struct cursor *c, __u32 ifindex) {
    struct iphdr *ip;
    if (!parse_ipv4(c, &ip)) {
        return TCX_DROP;
    }

    __be32 saddr = ip->saddr;

    // a client with no address yet must be able to ask for one.
    if (saddr == 0) {
        return ipv4_is_dhcp_client(c, ip) ? TCX_NEXT : TCX_DROP;
    }

    __u8 addr[16];
    map_ipv4(saddr, addr);

    return address_allowed(ifindex, addr) ? TCX_NEXT : TCX_DROP;
}

static __always_inline int address_is_link_local(const __u8 addr[16]) {
    return addr[0] == 0xfe && (addr[1] & 0xc0) == 0x80;
}

static __always_inline int guard_neighbour_advertisement(struct cursor *c, __u32 ifindex, __u8 nexthdr) {
    if (nexthdr != NEXTHDR_ICMP6) {
        return TCX_NEXT;
    }

    if (c->cur + sizeof(struct ndisc_nd_msg) > c->end) {
        return TCX_NEXT;
    }

    struct ndisc_nd_msg *msg = c->cur;

    if (msg->icmph.icmp6_type != NDISC_NEIGHBOUR_ADVERTISEMENT) {
        return TCX_NEXT;
    }

    __u8 addr[16];
    __builtin_memcpy(addr, &msg->target, 16);

    if (address_is_link_local(addr)) {
        return TCX_NEXT;
    }

    return address_allowed(ifindex, addr) ? TCX_NEXT : TCX_DROP;
}

static __always_inline int guard_ipv6(struct cursor *c, __u32 ifindex) {
    struct ipv6hdr *ip6;
    __u8 nexthdr;

    if (!parse_ipv6(c, &ip6, 1, NULL, &nexthdr)) {
        return TCX_DROP;
    }

    int advertisement = guard_neighbour_advertisement(c, ifindex, nexthdr);
    if (advertisement != TCX_NEXT) {
        return advertisement;
    }

    __u8 addr[16];
    __builtin_memcpy(addr, &ip6->saddr, 16);

    // duplicate address detection sends from the unspecified address, and
    // neighbour discovery from a link local one beanstack never assigned.
    if (address_is_link_local(addr)) {
        return TCX_NEXT;
    }

    __u8 unspecified = 1;
    for (int i = 0; i < 16; i++) {
        if (addr[i] != 0) {
            unspecified = 0;
            break;
        }
    }

    if (unspecified) {
        return TCX_NEXT;
    }

    return address_allowed(ifindex, addr) ? TCX_NEXT : TCX_DROP;
}

static __always_inline int guard_arp(struct cursor *c, __u32 ifindex) {
    struct arphdr *arp;
    if (!parse_arp(c, &arp)) {
        return TCX_DROP;
    }

    if (arp->ar_pro != bpf_htons(ETH_P_IP) || arp->ar_hln != 6 || arp->ar_pln != 4) {
        return TCX_DROP;
    }

    struct arpdata *arpdata;
    if (!parse_arpdata(c, &arpdata)) {
        return TCX_DROP;
    }

    if (arpdata->spa == 0) {
        return TCX_NEXT;
    }

    __u8 addr[16];
    map_ipv4(arpdata->spa, addr);

    return address_allowed(ifindex, addr) ? TCX_NEXT : TCX_DROP;
}

static __always_inline int guard(struct __sk_buff *skb) {
    __u32 ifindex = skb->ifindex;

    if (bpf_map_lookup_elem(&guarded_interfaces, &ifindex) == NULL) {
        return TCX_NEXT;
    }

    struct cursor c;
    cursor_from_skb(&c, skb);

    struct ethhdr *eth;
    if (!parse_eth(&c, &eth)) {
        return TCX_DROP;
    }

    switch (eth->h_proto) {
        case bpf_htons(ETH_P_IP):
            return guard_ipv4(&c, ifindex);

        case bpf_htons(ETH_P_IPV6):
            return guard_ipv6(&c, ifindex);

        case bpf_htons(ETH_P_ARP):
            return guard_arp(&c, ifindex);

        default:
            return TCX_NEXT;
    }
}

SEC("tcx/ingress")
int drop_spoofed_source(struct __sk_buff *skb) {
    return guard(skb);
}

SEC("tcx/egress")
int drop_spoofed_source_egress(struct __sk_buff *skb) {
    return guard(skb);
}

char __license[] SEC("license") = "Dual MIT/GPL";
