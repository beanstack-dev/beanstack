//go:build ignore

#include <linux/bpf.h>
#include <linux/if_ether.h>
#include <linux/if_packet.h>
#include <linux/ip.h>
#include <linux/udp.h>
#include <linux/pkt_cls.h>
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_endian.h>

#include "parser.h"

#define DHCP_SERVER_PORT 67
#define DHCP_CLIENT_PORT 68

#define DHCP6_SERVER_PORT 547

#define IP6_OFF ETH_HLEN
#define UDP6_OFF (IP6_OFF + (int)sizeof(struct ipv6hdr))
#define UDP6_CSUM_OFF (UDP6_OFF + (int)offsetof(struct udphdr, check))
#define ICMP6_OFF (IP6_OFF + (int)sizeof(struct ipv6hdr))
#define ICMP6_CSUM_OFF (ICMP6_OFF + (int)offsetof(struct icmp6hdr, icmp6_cksum))


#define IP_HDR_LEN 20

#define IP_OFF ETH_HLEN
#define IP_CSUM_OFF (IP_OFF + offsetof(struct iphdr, check))
#define IP_SRC_OFF (IP_OFF + offsetof(struct iphdr, saddr))
#define IP_DST_OFF (IP_OFF + offsetof(struct iphdr, daddr))

#define UDP_OFF (IP_OFF + IP_HDR_LEN)
#define UDP_CSUM_OFF (UDP_OFF + offsetof(struct udphdr, check))

#define DHCP_OFF (UDP_OFF + (int)sizeof(struct udphdr))
#define DHCP_GIADDR_OFF (DHCP_OFF + 24)
#define DHCP_CHADDR_OFF (DHCP_OFF + 28)

struct dhcp_config {
    __u32 iface;
    __u32 server_addr;
    __u32 relay_addr;
    __u8 mac_addr[6];
    __u8 daddr_base[16];
    __u8 server_addr6[16];
};

struct {
    __uint(type, BPF_MAP_TYPE_ARRAY);
    __type(key, __u32);
    __type(value, struct dhcp_config);
    __uint(max_entries, 1);
} dhcp_relay_config SEC(".maps");

static __always_inline struct dhcp_config *load_config(void) {
    __u32 idx = 0;
    return bpf_map_lookup_elem(&dhcp_relay_config, &idx);
}

struct ra_source {
    __u8 addr[16];
};

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __type(key, __u32);
    __type(value, struct ra_source);
    __uint(max_entries, 4096);
    __uint(pinning, LIBBPF_PIN_BY_NAME);
} ra_sources SEC(".maps");

static __always_inline int parse_ndp_icmp6(struct __sk_buff *skb, struct ethhdr **eth, struct ipv6hdr **ip6, struct icmp6hdr **icmp6) {
    struct cursor c;
    cursor_from_skb(&c, skb);

    if (!parse_ndp(&c, eth, ip6)) {
        return 0;
    }

    return parse_icmp6(&c, icmp6);
}

static __always_inline int relay_rs(struct __sk_buff *skb) {
    struct ethhdr *eth;
    struct ipv6hdr *ip6;
    struct icmp6hdr *icmp6;

    if (!parse_ndp_icmp6(skb, &eth, &ip6, &icmp6)) {
        return TCX_NEXT;
    }

    if (icmp6->icmp6_type != NDISC_ROUTER_SOLICITATION) {
        return TCX_NEXT;
    }

    __u32 ifindex = skb->ifindex;
    if (bpf_map_lookup_elem(&ra_sources, &ifindex) == NULL) {
        return TCX_NEXT;
    }

    struct dhcp_config *cfg = load_config();
    if (cfg == NULL) {
        return TCX_NEXT;
    }

    __wsum delta = stamp_ipv6_daddr(skb, eth, ip6, cfg->daddr_base, cfg->mac_addr);
    bpf_l4_csum_replace(skb, ICMP6_CSUM_OFF, 0, delta, BPF_F_PSEUDO_HDR);

    return bpf_redirect(cfg->iface, 0);
}

static __always_inline int deliver_ra(struct __sk_buff *skb) {
    struct ethhdr *eth;
    struct ipv6hdr *ip6;
    struct icmp6hdr *icmp6;

    if (!parse_ndp_icmp6(skb, &eth, &ip6, &icmp6)) {
        return TCX_NEXT;
    }

    if (icmp6->icmp6_type != NDISC_ROUTER_ADVERTISEMENT) {
        return TCX_NEXT;
    }

    struct dhcp_config *cfg = load_config();
    if (cfg == NULL) {
        return TCX_NEXT;
    }

    if (__builtin_memcmp(ip6->saddr.in6_u.u6_addr8, cfg->daddr_base, 6) != 0) {
        return TCX_NEXT;
    }

    __u32 ifindex = stamped_ifindex(ip6);
    if (ifindex == 0) {
        return TCX_NEXT;
    }

    struct ra_source *source = bpf_map_lookup_elem(&ra_sources, &ifindex);
    if (source == NULL) {
        return TCX_NEXT;
    }

    __wsum delta = unstamp_ipv6_saddr(eth, ip6, source->addr, cfg->mac_addr);
    bpf_l4_csum_replace(skb, ICMP6_CSUM_OFF, 0, delta, BPF_F_PSEUDO_HDR);

    return bpf_redirect(ifindex, BPF_F_INGRESS);
}

static __always_inline int parse_dhcp6_udp(struct __sk_buff *skb, struct ethhdr **eth, struct ipv6hdr **ip6, struct udphdr **udp) {
    struct cursor c;
    cursor_from_skb(&c, skb);

    if (!parse_eth(&c, eth)) {
        return 0;
    }

    if ((*eth)->h_proto != bpf_htons(ETH_P_IPV6)) {
        return 0;
    }

    if (!parse_ipv6(&c, ip6, 0, NULL, NULL)) {
        return 0;
    }

    if ((*ip6)->nexthdr != IPPROTO_UDP) {
        return 0;
    }

    return parse_udp(&c, udp);
}

static __always_inline int relay_dhcp6(struct __sk_buff *skb) {
    struct ethhdr *eth;
    struct ipv6hdr *ip6;
    struct udphdr *udp;

    if (!parse_dhcp6_udp(skb, &eth, &ip6, &udp)) {
        return TCX_NEXT;
    }

    if (udp->dest != bpf_htons(DHCP6_SERVER_PORT)) {
        return TCX_NEXT;
    }

    struct dhcp_config *cfg = load_config();
    if (cfg == NULL) {
        return TCX_NEXT;
    }

    __wsum delta = stamp_ipv6_daddr(skb, eth, ip6, cfg->daddr_base, cfg->mac_addr);
    bpf_l4_csum_replace(skb, UDP6_CSUM_OFF, 0, delta, BPF_F_PSEUDO_HDR);

    return bpf_redirect(cfg->iface, 0);
}

static __always_inline int deliver_dhcp6(struct __sk_buff *skb) {
    struct ethhdr *eth;
    struct ipv6hdr *ip6;
    struct udphdr *udp;

    if (!parse_dhcp6_udp(skb, &eth, &ip6, &udp)) {
        return TCX_NEXT;
    }

    if (udp->source != bpf_htons(DHCP6_SERVER_PORT)) {
        return TCX_NEXT;
    }

    struct dhcp_config *cfg = load_config();
    if (cfg == NULL) {
        return TCX_NEXT;
    }

    if (__builtin_memcmp(ip6->saddr.in6_u.u6_addr8, cfg->daddr_base, 6) != 0) {
        return TCX_NEXT;
    }

    __u32 ifindex = stamped_ifindex(ip6);
    if (ifindex == 0) {
        return TCX_NEXT;
    }

    __wsum delta = unstamp_ipv6_saddr(eth, ip6, cfg->server_addr6, cfg->mac_addr);
    bpf_l4_csum_replace(skb, UDP6_CSUM_OFF, 0, delta, BPF_F_PSEUDO_HDR);

    return bpf_redirect(ifindex, BPF_F_INGRESS);
}

// Only ihl == 5 is handled. Every dhcp client emits a bare header, and bailing
// out beats computing offsets from a length the rewrite paths below assume.
static __always_inline int parse_dhcp_udp(struct __sk_buff *skb, struct iphdr **ip, struct udphdr **udp) {
    struct cursor c;
    cursor_from_skb(&c, skb);

    struct ethhdr *eth;
    if (!parse_eth(&c, &eth)) {
        return 0;
    }

    if (eth->h_proto != bpf_htons(ETH_P_IP)) {
        return 0;
    }

    struct iphdr *iph = c.cur;
    if ((void *)(iph + 1) > c.end) {
        return 0;
    }

    if (iph->ihl != 5 || iph->protocol != IPPROTO_UDP) {
        return 0;
    }

    c.cur += IP_HDR_LEN;

    struct udphdr *udph = c.cur;
    if ((void *)(udph + 1) > c.end) {
        return 0;
    }

    *ip = iph;
    *udp = udph;
    return 1;
}

static __always_inline void rewrite_addr(struct __sk_buff *skb, int off, __u32 old, __u32 new, __u16 csum) {
    bpf_l3_csum_replace(skb, IP_CSUM_OFF, old, new, sizeof(new));

    if (csum != 0) {
        bpf_l4_csum_replace(skb, UDP_CSUM_OFF, old, new, BPF_F_PSEUDO_HDR | sizeof(new));
    }

    bpf_skb_store_bytes(skb, off, &new, sizeof(new), 0);
}

SEC("tcx/egress")
int relay_dhcp_to_service(struct __sk_buff *skb) {
    struct iphdr *ip;
    struct udphdr *udp;

    int relayed = relay_rs(skb);
    if (relayed != TCX_NEXT) {
        return relayed;
    }

    relayed = relay_dhcp6(skb);
    if (relayed != TCX_NEXT) {
        return relayed;
    }

    if (!parse_dhcp_udp(skb, &ip, &udp)) {
        return TCX_NEXT;
    }

    if (udp->dest != bpf_htons(DHCP_SERVER_PORT)) {
        return TCX_NEXT;
    }

    struct dhcp_config *cfg = load_config();
    if (cfg == NULL) {
        return TCX_NEXT;
    }

    // every helper below that can touch the packet invalidates ip and udp, so
    // read everything needed out of them first.
    __u32 old_saddr = ip->saddr;
    __u32 old_daddr = ip->daddr;
    __u16 csum = udp->check;

    __u32 ifindex = bpf_htonl(skb->ifindex);

    __u32 old_giaddr;
    if (bpf_skb_load_bytes(skb, DHCP_GIADDR_OFF, &old_giaddr, sizeof(old_giaddr)) < 0) {
        return TCX_NEXT;
    }

    if (csum != 0) {
        bpf_l4_csum_replace(skb, UDP_CSUM_OFF, old_giaddr, ifindex, sizeof(ifindex));
    }

    bpf_skb_store_bytes(skb, DHCP_GIADDR_OFF, &ifindex, sizeof(ifindex), 0);

    rewrite_addr(skb, IP_SRC_OFF, old_saddr, cfg->relay_addr, csum);
    rewrite_addr(skb, IP_DST_OFF, old_daddr, cfg->server_addr, csum);

    struct cursor c;
    cursor_from_skb(&c, skb);

    struct ethhdr *eth;
    if (!parse_eth(&c, &eth)) {
        return TCX_DROP;
    }

    __builtin_memcpy(eth->h_dest, cfg->mac_addr, 6);
    __builtin_memcpy(eth->h_source, cfg->mac_addr, 6);

    if (bpf_skb_change_type(skb, PACKET_HOST) != 0) {
        return TCX_DROP;
    }

    return bpf_redirect(cfg->iface, 0);
}

// Runs on the way back out of the service namespace: the reply is addressed to
// the relay address and still carries the originating ifindex in giaddr.
SEC("tcx/ingress")
int deliver_dhcp_to_instance(struct __sk_buff *skb) {
    struct iphdr *ip;
    struct udphdr *udp;

    int delivered = deliver_ra(skb);
    if (delivered != TCX_NEXT) {
        return delivered;
    }

    delivered = deliver_dhcp6(skb);
    if (delivered != TCX_NEXT) {
        return delivered;
    }

    if (!parse_dhcp_udp(skb, &ip, &udp)) {
        return TCX_NEXT;
    }

    if (udp->source != bpf_htons(DHCP_SERVER_PORT)) {
        return TCX_NEXT;
    }

    struct dhcp_config *cfg = load_config();
    if (cfg == NULL) {
        return TCX_NEXT;
    }

    if (ip->daddr != cfg->relay_addr) {
        return TCX_NEXT;
    }

    __u32 old_saddr = ip->saddr;
    __u32 old_daddr = ip->daddr;
    __u16 csum = udp->check;

    __u32 giaddr;
    if (bpf_skb_load_bytes(skb, DHCP_GIADDR_OFF, &giaddr, sizeof(giaddr)) < 0) {
        return TCX_NEXT;
    }

    __u32 ifindex = bpf_ntohl(giaddr);
    if (ifindex == 0) {
        return TCX_NEXT;
    }

    __u8 chaddr[6];
    if (bpf_skb_load_bytes(skb, DHCP_CHADDR_OFF, chaddr, sizeof(chaddr)) < 0) {
        return TCX_NEXT;
    }

    __u32 zero = 0;

    if (csum != 0) {
        bpf_l4_csum_replace(skb, UDP_CSUM_OFF, giaddr, zero, sizeof(zero));
    }

    bpf_skb_store_bytes(skb, DHCP_GIADDR_OFF, &zero, sizeof(zero), 0);

    __u32 broadcast = 0xffffffff;
    rewrite_addr(skb, IP_SRC_OFF, old_saddr, cfg->server_addr, csum);
    rewrite_addr(skb, IP_DST_OFF, old_daddr, broadcast, csum);

    struct cursor c;
    cursor_from_skb(&c, skb);

    struct ethhdr *eth;
    if (!parse_eth(&c, &eth)) {
        return TCX_DROP;
    }

    __builtin_memcpy(eth->h_dest, chaddr, 6);
    __builtin_memcpy(eth->h_source, cfg->mac_addr, 6);

    return bpf_redirect(ifindex, BPF_F_INGRESS);
}

char __license[] SEC("license") = "Dual MIT/GPL";
