//go:build ignore

#include "parser.h"

#define DHCP_SERVER_PORT 67
#define DHCP_CLIENT_PORT 68

#define DHCPV6_SERVER_PORT 547
#define DHCPV6_CLIENT_PORT 546

#define BOOTREPLY 2

struct dhcphdr {
    __u8 op;
    __u8 htype;
    __u8 hlen;
    __u8 hops;
    __u32 xid;
    __u16 secs;
    __u16 flags;
    __u32 ciaddr;
    __u32 yiaddr;
    __u32 siaddr;
    __u32 giaddr;
    __u8 chaddr[16];
} __attribute__((packed));

struct dhcp_client {
    __u8 mac[6];
};

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __type(key, __u32);
    __type(value, struct dhcp_client);
    __uint(max_entries, 4096);
} dhcp_clients SEC(".maps");

static __always_inline int guard_ipv4(struct cursor *c, struct dhcp_client *client) {
    struct iphdr *ip;
    if (!parse_ipv4(c, &ip)) {
        return TCX_NEXT;
    }

    if (ip->protocol != IPPROTO_UDP) {
        return TCX_NEXT;
    }

    struct udphdr *udp;
    if (!parse_udp(c, &udp)) {
        return TCX_NEXT;
    }

    __u16 sport = bpf_ntohs(udp->source);
    __u16 dport = bpf_ntohs(udp->dest);

    if (sport != DHCP_SERVER_PORT && dport != DHCP_SERVER_PORT && dport != DHCP_CLIENT_PORT) {
        return TCX_NEXT;
    }

    if (sport == DHCP_SERVER_PORT || dport == DHCP_CLIENT_PORT) {
        return TCX_DROP;
    }

    struct dhcphdr *dhcp = c->cur;
    if ((void *)(dhcp + 1) > c->end) {
        return TCX_DROP;
    }

    if (dhcp->op == BOOTREPLY) {
        return TCX_DROP;
    }

    for (int i = 0; i < 6; i++) {
        if (dhcp->chaddr[i] != client->mac[i]) {
            return TCX_DROP;
        }
    }

    return TCX_NEXT;
}

static __always_inline int guard_ipv6(struct cursor *c) {
    struct ipv6hdr *ip6;
    __u8 nexthdr;

    if (!parse_ipv6(c, &ip6, 1, NULL, &nexthdr)) {
        return TCX_DROP;
    }

    if (nexthdr == NEXTHDR_ICMP6) {
        struct icmp6hdr *icmp6;
        if (!parse_icmp6(c, &icmp6)) {
            return TCX_NEXT;
        }

        if (icmp6->icmp6_type == NDISC_ROUTER_ADVERTISEMENT || icmp6->icmp6_type == NDISC_REDIRECT) {
            return TCX_DROP;
        }

        return TCX_NEXT;
    }

    if (nexthdr != IPPROTO_UDP) {
        return TCX_NEXT;
    }

    struct udphdr *udp;
    if (!parse_udp(c, &udp)) {
        return TCX_NEXT;
    }

    if (bpf_ntohs(udp->source) == DHCPV6_SERVER_PORT || bpf_ntohs(udp->dest) == DHCPV6_CLIENT_PORT) {
        return TCX_DROP;
    }

    return TCX_NEXT;
}

static __always_inline int guard(struct __sk_buff *skb) {
    __u32 ifindex = skb->ifindex;

    struct dhcp_client *client = bpf_map_lookup_elem(&dhcp_clients, &ifindex);
    if (client == NULL) {
        return TCX_NEXT;
    }

    struct cursor c;
    cursor_from_skb(&c, skb);

    struct ethhdr *eth;
    if (!parse_eth(&c, &eth)) {
        return TCX_NEXT;
    }

    switch (eth->h_proto) {
        case bpf_htons(ETH_P_IP):
            return guard_ipv4(&c, client);

        case bpf_htons(ETH_P_IPV6):
            return guard_ipv6(&c);

        default:
            return TCX_NEXT;
    }
}

// a container's traffic arrives on the veth host end, a vm's leaves through its
// macvtap: same checks, opposite hooks, chosen per adapter type.
SEC("tcx/ingress")
int drop_illegal_dhcp(struct __sk_buff *skb) {
    return guard(skb);
}

SEC("tcx/egress")
int drop_illegal_dhcp_egress(struct __sk_buff *skb) {
    return guard(skb);
}

char __license[] SEC("license") = "Dual MIT/GPL";
