//go:build ignore

#include <linux/bpf.h>
#include <linux/if_ether.h>
#include <linux/if_packet.h>
#include <linux/ip.h>
#include <linux/tcp.h>
#include <linux/udp.h>
#include <linux/pkt_cls.h>
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_endian.h>

#include "parser.h"

#define DHCP6_SERVER_PORT 547

#define IP6_L4_OFF (ETH_HLEN + (int)sizeof(struct ipv6hdr))

struct meta_config {
    __u32 iface;
    __u8 mac_addr[6];
    __u8 saddr_base[16];
    __u8 daddr_base[16];
};

struct {
    __uint(type, BPF_MAP_TYPE_ARRAY);
    __type(key, __u32);
    __type(value, struct meta_config);
    __uint(max_entries, 1);
} metadata_service_config SEC(".maps");


static __always_inline struct meta_config * load_config(void) {
    __u32 idx = 0;
    struct meta_config *cfg = bpf_map_lookup_elem(&metadata_service_config, &idx);
    return cfg;
}

// in network byte order
volatile const uint32_t metadata_addr_ipv4;

volatile const __u32 metadata_addr_ipv6[4];

static __always_inline int is_metadata_addr_ipv6(struct in6_addr *addr) {
    return addr->in6_u.u6_addr32[0] == metadata_addr_ipv6[0] &&
        addr->in6_u.u6_addr32[1] == metadata_addr_ipv6[1] &&
        addr->in6_u.u6_addr32[2] == metadata_addr_ipv6[2] &&
        addr->in6_u.u6_addr32[3] == metadata_addr_ipv6[3];
}

static __always_inline void metadata_addr_ipv6_bytes(__u8 out[16]) {
    __u32 words[4] = {
        metadata_addr_ipv6[0],
        metadata_addr_ipv6[1],
        metadata_addr_ipv6[2],
        metadata_addr_ipv6[3],
    };

    __builtin_memcpy(out, words, 16);
}

struct gateway_config {
    __u8 gateway_addr[16];
    __u32 gateway_ifindex;
    __u8 gateway_mac[6];
};

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __type(key, __u32);
    __type(value, struct gateway_config);
    __uint(max_entries, 1024);
} gateway_configs SEC(".maps");

static __always_inline struct gateway_config * load_gateway_config(__u32 ifindex) {
    return bpf_map_lookup_elem(&gateway_configs, &ifindex);
}

static __always_inline int fix_ipv6_l4_checksum(struct __sk_buff *skb, __u8 nexthdr, __wsum delta) {
    switch (nexthdr) {
    case IPPROTO_TCP:
        return bpf_l4_csum_replace(skb, IP6_L4_OFF + offsetof(struct tcphdr, check), 0, delta, BPF_F_PSEUDO_HDR);
    case IPPROTO_UDP:
        return bpf_l4_csum_replace(skb, IP6_L4_OFF + offsetof(struct udphdr, check), 0, delta, BPF_F_PSEUDO_HDR | BPF_F_MARK_MANGLED_0);
    case IPPROTO_ICMPV6:
        return bpf_l4_csum_replace(skb, IP6_L4_OFF + offsetof(struct icmp6hdr, icmp6_cksum), 0, delta, BPF_F_PSEUDO_HDR);
    default:
        return -1;
    }
}

static __always_inline int redirect_ipv6_to_gateway(struct ipv6hdr *ip6, __u32 ifindex) {
    struct gateway_config *gw = load_gateway_config(ifindex);
    if (gw == NULL) {
        return TCX_NEXT;
    }

    if (__builtin_memcmp(gw->gateway_addr, &ip6->daddr, 16) != 0) {
        return TCX_NEXT;
    }

    return bpf_redirect(gw->gateway_ifindex, BPF_F_INGRESS);
}

static __always_inline int relay_ipv6_to_metadata_service(struct __sk_buff *skb, struct ethhdr *eth, struct ipv6hdr *ip6) {
    struct meta_config *cfg = load_config();
    if (cfg == NULL) {
        return TCX_DROP;
    }

    __u8 nexthdr = ip6->nexthdr;

    __wsum delta = stamp_ipv6_daddr(skb, eth, ip6, cfg->daddr_base, cfg->mac_addr);
    if (fix_ipv6_l4_checksum(skb, nexthdr, delta) != 0) {
        return TCX_DROP;
    }

    if (bpf_skb_change_type(skb, PACKET_HOST) != 0) {
        return TCX_DROP;
    }

    return bpf_redirect(cfg->iface, 0);
}

static __always_inline int handle_ipv6_from_instance(struct __sk_buff *skb, struct cursor *c, struct ethhdr *eth) {
    struct ipv6hdr *ip6;

    if (!parse_ipv6(c, &ip6, 0, NULL, NULL)) {
        return TCX_NEXT;
    }

    if (is_metadata_addr_ipv6(&ip6->daddr)) {
        return relay_ipv6_to_metadata_service(skb, eth, ip6);
    }

    return redirect_ipv6_to_gateway(ip6, skb->ifindex);
}

SEC("tcx/egress")
int redirect_to_metadata_service(struct __sk_buff *skb) {
    struct cursor c;
    cursor_from_skb(&c, skb);

    struct ethhdr *eth;
    struct iphdr *ip;

    if (!parse_eth(&c, &eth)) {
        return TCX_NEXT;
    }

    if (eth->h_proto == bpf_htons(ETH_P_IPV6)) {
        return handle_ipv6_from_instance(skb, &c, eth);
    }

    if (eth->h_proto != bpf_htons(ETH_P_IP)) {
        return TCX_NEXT;
    }

    if (!parse_ipv4(&c, &ip)) {
        return TCX_NEXT;
    }

    if (ip->daddr != metadata_addr_ipv4) {
        struct gateway_config *gw = load_gateway_config(skb->ifindex);
        if (gw != NULL) {
            __u8 daddr[16];
            map_ipv4(ip->daddr, daddr);

            if (__builtin_memcmp(gw->gateway_addr, daddr, 16) == 0) {
                return bpf_redirect(gw->gateway_ifindex, BPF_F_INGRESS);
            }
        }

        return TCX_NEXT;
    }

    struct ethhdr eth_copy = *eth;
    struct iphdr ip_copy = *ip;

    int ret = bpf_skb_change_proto(skb, bpf_htons(ETH_P_IPV6), 0);
    if (ret) {
        return TCX_DROP;
    }

    ret = bpf_skb_change_type(skb, PACKET_HOST);
    if (ret) {
        return TCX_DROP;
    }

    cursor_from_skb(&c, skb);
    if (!parse_eth(&c, &eth)) {
        return TCX_DROP;
    }

    *eth = eth_copy;
    eth->h_proto = bpf_htons(ETH_P_IPV6);

    if (c.cur + sizeof(struct ipv6hdr) > c.end) {
        return TCX_DROP;
    }

    struct ipv6hdr *ipv6 = c.cur;

    __builtin_memset(ipv6, 0, sizeof(*ipv6));
    ipv6->version = 6;
    ipv6->payload_len = bpf_htons(bpf_ntohs(ip_copy.tot_len) - ip_copy.ihl * 4);
    ipv6->nexthdr = ip_copy.protocol;
    ipv6->hop_limit = 1;

    struct meta_config *cfg = load_config();
    if (cfg == NULL) {
        return TCX_DROP;
    }

    __builtin_memcpy(ipv6->saddr.in6_u.u6_addr8, cfg->saddr_base, 16);
    __builtin_memcpy(ipv6->daddr.in6_u.u6_addr8, cfg->daddr_base, 16);

    ipv6->saddr.in6_u.u6_addr32[3] = ip_copy.saddr;
    ipv6->daddr.in6_u.u6_addr32[3] = bpf_htonl(skb->ifindex);
    __builtin_memcpy(ipv6->daddr.in6_u.u6_addr8 + 6, eth->h_source, 6);

    __builtin_memcpy(eth->h_dest, cfg->mac_addr, 6);
    __builtin_memcpy(eth->h_source, cfg->mac_addr, 6);

    if (ip_copy.protocol == IPPROTO_TCP) {
        __wsum csum_delta = bpf_csum_diff((void *)&ip_copy.saddr, 8, (void *)&ipv6->saddr, 32, 0);
        bpf_l4_csum_replace(skb, sizeof(struct ethhdr) + sizeof(struct ipv6hdr) + offsetof(struct tcphdr, check), 0, csum_delta, BPF_F_PSEUDO_HDR);
    } else if (ip_copy.protocol == IPPROTO_UDP) {
        __wsum csum_delta = bpf_csum_diff((void *)&ip_copy.saddr, 8, (void *)&ipv6->saddr, 32, 0);
        bpf_l4_csum_replace(skb, sizeof(struct ethhdr) + sizeof(struct ipv6hdr) + offsetof(struct udphdr, check), 0, csum_delta, BPF_F_PSEUDO_HDR | BPF_F_MARK_MANGLED_0);
    }

    return bpf_redirect(cfg->iface, 0);
}

SEC("netkit/primary")
int nk_primary(struct __sk_buff *skb) {
    return TCX_PASS;
}

static __always_inline int deliver_ipv6_response_to_vm(struct __sk_buff *skb, struct cursor *c, struct ethhdr *eth, struct ipv6hdr *ipv6, struct meta_config *cfg) {
    __u8 nexthdr = ipv6->nexthdr;

    if (nexthdr == IPPROTO_UDP) {
        struct udphdr *udp;
        if (!parse_udp(c, &udp)) {
            return TCX_NEXT;
        }

        if (udp->source == bpf_htons(DHCP6_SERVER_PORT)) {
            return TCX_NEXT;
        }
    }

    if (nexthdr == IPPROTO_ICMPV6 && ipv6->hop_limit == NDP_HOP_LIMIT) {
        return TCX_NEXT;
    }

    __u32 ifindex = stamped_ifindex(ipv6);
    if (ifindex == 0) {
        return TCX_NEXT;
    }

    __u8 new_saddr[16];
    metadata_addr_ipv6_bytes(new_saddr);

    __wsum delta = unstamp_ipv6_saddr(eth, ipv6, new_saddr, cfg->mac_addr);
    if (fix_ipv6_l4_checksum(skb, nexthdr, delta) != 0) {
        return TCX_DROP;
    }

    return bpf_redirect(ifindex, BPF_F_INGRESS);
}

// Runs after the reply crosses back from beanstack-metadata unconverted, still
// carrying the target VM's tap ifindex/mac in its address bytes.
SEC("tcx/ingress")
int deliver_metadata_response_to_vm(struct __sk_buff *skb) {
    struct cursor c;
    cursor_from_skb(&c, skb);
    struct ethhdr *eth;
    struct ipv6hdr *ipv6;

    if (!parse_eth(&c, &eth)) {
        return TCX_DROP;
    }

    if (eth->h_proto != bpf_htons(ETH_P_IPV6)) {
        return TCX_NEXT;
    }

    __u8 proto;
    if (!parse_ipv6(&c, &ipv6, 1, NULL, &proto)) {
        return TCX_DROP;
    }

    struct meta_config *cfg = load_config();
    if (cfg == NULL) {
        return TCX_DROP;
    }

    // response, so saddr/daddr are swapped relative to the request
    if (__builtin_memcmp(ipv6->saddr.in6_u.u6_addr8, cfg->daddr_base, 6) != 0) {
        return TCX_NEXT;
    }

    if (__builtin_memcmp(ipv6->daddr.in6_u.u6_addr8, cfg->saddr_base, 12) != 0) {
        return deliver_ipv6_response_to_vm(skb, &c, eth, ipv6, cfg);
    }

    struct ipv6hdr ipv6_copy = *ipv6;

    int ret = bpf_skb_change_proto(skb, bpf_htons(ETH_P_IP), 0);
    if (ret) {
        return TCX_DROP;
    }

    cursor_from_skb(&c, skb);
    if (!parse_eth(&c, &eth)) {
        return TCX_DROP;
    }

    struct iphdr *ip = c.cur;

    c.cur += sizeof(*ip);

    if (c.cur > c.end) {
        return TCX_DROP;
    }

    __u32 iface = bpf_ntohl(ipv6_copy.saddr.in6_u.u6_addr32[3]);

    __builtin_memcpy(eth->h_dest, ipv6_copy.saddr.in6_u.u6_addr8 + 6, 6);
    __builtin_memcpy(eth->h_source, cfg->mac_addr, 6);

    eth->h_proto = bpf_htons(ETH_P_IP);

    __builtin_memset(ip, 0, sizeof(*ip));
    ip->version = 4;
    ip->ihl = 5;
    ip->tot_len = bpf_htons(bpf_ntohs(ipv6_copy.payload_len) + ip->ihl * 4);
    ip->protocol = ipv6_copy.nexthdr;
    ip->ttl = 1;
    ip->saddr = metadata_addr_ipv4;
    ip->daddr = ipv6_copy.daddr.in6_u.u6_addr32[3];

    ip->check = ~bpf_csum_diff(NULL, 0, (void*)ip, sizeof(*ip), 0);

    if (ip->protocol == IPPROTO_TCP) {
        __wsum csum_delta = bpf_csum_diff((void *)&ipv6_copy.saddr, 32, (void *)&ip->saddr, 8, 0);
        bpf_l4_csum_replace(skb, sizeof(struct ethhdr) + sizeof(struct iphdr) + offsetof(struct tcphdr, check), 0, csum_delta, BPF_F_PSEUDO_HDR);
    } else if (ip->protocol == IPPROTO_UDP) {
        __wsum csum_delta = bpf_csum_diff((void *)&ipv6_copy.saddr, 32, (void *)&ip->saddr, 8, 0);
        bpf_l4_csum_replace(skb, sizeof(struct ethhdr) + sizeof(struct iphdr) + offsetof(struct udphdr, check), 0, csum_delta, BPF_F_PSEUDO_HDR | BPF_F_MARK_MANGLED_0);
    }

    return bpf_redirect(iface, BPF_F_INGRESS);
}


char __license[] SEC("license") = "Dual MIT/GPL";
