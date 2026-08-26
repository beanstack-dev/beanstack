//go:build ignore

#include <linux/bpf.h>
#include <linux/if_ether.h>
#include <linux/if_packet.h>
#include <linux/ip.h>
#include <linux/tcp.h>
#include <linux/pkt_cls.h>
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_endian.h>

#include "parser.h"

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

struct gateway_config {
    __u32 gateway_addr;
    __u32 gateway_ifindex;
    __u8 gateway_mac[6];
    __u8 gateway_in_same_netns;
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

static __always_inline int build_arp_reply(struct ethhdr *eth, struct arphdr *arp, struct arpdata *arpdata, __u32 responder_addr, const __u8 responder_mac[6]) {
    arpdata->tpa = arpdata->spa;
    arpdata->spa = responder_addr;

    __builtin_memcpy(arpdata->tha, arpdata->sha, 6);
    __builtin_memcpy(eth->h_dest, arpdata->sha, 6);

    __builtin_memcpy(arpdata->sha, responder_mac, 6);
    __builtin_memcpy(eth->h_source, responder_mac, 6);

    arp->ar_op = bpf_htons(2);

    return XDP_TX;
}

SEC("xdp")
int instance_addr_responder(struct xdp_md* ctx) {
    struct cursor c;
    cursor_from_xdp_md(&c, ctx);

    struct ethhdr *eth;

    if (!parse_eth(&c, &eth)) {
        return XDP_PASS;
    }

    if (eth->h_proto == bpf_htons(ETH_P_ARP)) {
        struct arphdr *arp;
        struct arpdata *arpdata;
        bpf_printk("arp");

        if (
            !parse_arp(&c, &arp) ||
            arp->ar_hrd != bpf_htons(1) ||
            arp->ar_pro != bpf_htons(ETH_P_IP) ||
            arp->ar_hln != 6 ||
            arp->ar_pln != 4 ||
            arp->ar_op != bpf_htons(1) ||
            !parse_arpdata(&c, &arpdata)
        ) {
            return XDP_PASS;
        }

        if (arpdata->tpa == metadata_addr_ipv4) {
            struct meta_config *cfg = load_config();
            if (cfg == NULL) {
                return XDP_ABORTED;
            }

            return build_arp_reply(eth, arp, arpdata, metadata_addr_ipv4, cfg->mac_addr);
        }

        struct gateway_config *gw = load_gateway_config(ctx->ingress_ifindex);
        if (gw != NULL && arpdata->tpa == gw->gateway_addr) {
            return build_arp_reply(eth, arp, arpdata, gw->gateway_addr, gw->gateway_mac);
        }

        return XDP_PASS;
    }

    return XDP_PASS;
}

SEC("tcx/egress")
int redirect_to_metadata_service(struct __sk_buff *skb) {
    struct cursor c;
    cursor_from_skb(&c, skb);

    struct ethhdr *eth;
    struct iphdr *ip;

    if (!parse_eth(&c, &eth)) {
        return TCX_PASS;
    }

    if (eth->h_proto == bpf_htons(ETH_P_ARP)) {
        struct arphdr *arp;
        struct arpdata *arpdata;

        if (
            !parse_arp(&c, &arp) ||
            arp->ar_hrd != bpf_htons(1) ||
            arp->ar_pro != bpf_htons(ETH_P_IP) ||
            arp->ar_hln != 6 ||
            arp->ar_pln != 4 ||
            arp->ar_op != bpf_htons(1) ||
            !parse_arpdata(&c, &arpdata)
        ) {
            return TCX_PASS;
        }

        struct gateway_config *gw = load_gateway_config(skb->ifindex);
        if (gw == NULL || arpdata->tpa != gw->gateway_addr) {
            return TCX_PASS;
        }

        build_arp_reply(eth, arp, arpdata, gw->gateway_addr, gw->gateway_mac);

        return bpf_redirect(skb->ifindex, BPF_F_INGRESS);
    }

    if (eth->h_proto != bpf_htons(ETH_P_IP)) {
        return TCX_PASS;
    }

    if (!parse_ipv4(&c, &ip)) {
        return TCX_PASS;
    }

    if (ip->daddr != metadata_addr_ipv4) {
        struct gateway_config *gw = load_gateway_config(skb->ifindex);
        if (gw != NULL && ip->daddr == gw->gateway_addr && gw->gateway_in_same_netns) {
            return bpf_redirect(gw->gateway_ifindex, BPF_F_INGRESS);
        }

        return TCX_PASS;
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
    }

    return bpf_redirect(cfg->iface, 0);
}

SEC("netkit/primary")
int nk_primary(struct __sk_buff *skb) {
    return TCX_PASS;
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
        return TCX_PASS;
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
        return TCX_PASS;
    }

    if (__builtin_memcmp(ipv6->daddr.in6_u.u6_addr8, cfg->saddr_base, 12) != 0) {
        return TCX_PASS;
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
    }

    return bpf_redirect(iface, BPF_F_INGRESS);
}


char __license[] SEC("license") = "Dual MIT/GPL";
