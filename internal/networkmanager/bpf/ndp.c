//go:build ignore

#include <linux/bpf.h>
#include <linux/if_ether.h>
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_endian.h>

#include "parser.h"

#define NEXTHDR_ICMP6 58
#define NDP_HOP_LIMIT 255
#define NDP_MSG_LEN 32
#define NDP_BARE_MSG_LEN 24

#define NDP_NA_FLAG_ROUTER    0x80
#define NDP_NA_FLAG_SOLICITED 0x40
#define NDP_NA_FLAG_OVERRIDE  0x20

_Static_assert(sizeof(struct ndisc_nd_msg) == NDP_BARE_MSG_LEN, "nd msg is not 24 bytes");
_Static_assert(sizeof(struct ndisc_nd_msg) + 8 == NDP_MSG_LEN, "ndp message is not a nd msg plus one link-layer option");

struct ndp_response_key {
    __u32 ifindex;
    __u8 addr[16];
};

struct ndp_response {
    __u8 mac[6];
    __u8 router;
};

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __type(key, struct ndp_response_key);
    __type(value, struct ndp_response);
    __uint(max_entries, 4096);
} ndp_responses SEC(".maps");

struct icmp6_pseudo {
    struct in6_addr src;
    struct in6_addr dst;
    __be32 len;
    __u8 zero[3];
    __u8 nexthdr;
};

static __always_inline __u16 csum_fold(__wsum csum) {
    csum = (csum & 0xffff) + (csum >> 16);
    csum = (csum & 0xffff) + (csum >> 16);

    return (__u16)~csum;
}

static __always_inline __u16 icmp6_checksum(struct in6_addr *src, struct in6_addr *dst, void *msg, __u32 len) {
    struct icmp6_pseudo pseudo;

    __builtin_memset(&pseudo, 0, sizeof(pseudo));
    __builtin_memcpy(&pseudo.src, src, 16);
    __builtin_memcpy(&pseudo.dst, dst, 16);
    pseudo.len = bpf_htonl(len);
    pseudo.nexthdr = NEXTHDR_ICMP6;

    __wsum csum = bpf_csum_diff(NULL, 0, (__be32 *)&pseudo, sizeof(pseudo), 0);
    csum = bpf_csum_diff(NULL, 0, (__be32 *)msg, len, csum);

    return csum_fold(csum);
}

static __always_inline int address_is_unspecified(struct in6_addr *addr) {
    return addr->in6_u.u6_addr32[0] == 0 &&
        addr->in6_u.u6_addr32[1] == 0 &&
        addr->in6_u.u6_addr32[2] == 0 &&
        addr->in6_u.u6_addr32[3] == 0;
}

static __always_inline int parse_ndp_request(struct cursor *c, struct ethhdr **eth, struct ipv6hdr **ip6) {
    if (!parse_eth(c, eth)) {
        return 0;
    }

    if ((*eth)->h_proto != bpf_htons(ETH_P_IPV6)) {
        return 0;
    }

    if (!parse_ipv6(c, ip6, 0, NULL, NULL)) {
        return 0;
    }

    if ((*ip6)->nexthdr != NEXTHDR_ICMP6) {
        return 0;
    }

    if ((*ip6)->hop_limit != NDP_HOP_LIMIT) {
        return 0;
    }

    return 1;
}

static __always_inline void write_neighbour_advertisement(
    struct ethhdr *eth,
    struct ipv6hdr *ip6,
    struct ndisc_nd_msg *msg,
    struct ndp_response *response,
    __u16 len
) {
    __u8 flags = NDP_NA_FLAG_SOLICITED | NDP_NA_FLAG_OVERRIDE;
    if (response->router != 0) {
        flags |= NDP_NA_FLAG_ROUTER;
    }

    __builtin_memcpy(eth->h_dest, eth->h_source, 6);
    __builtin_memcpy(eth->h_source, response->mac, 6);

    __builtin_memcpy(&ip6->daddr, &ip6->saddr, 16);
    __builtin_memcpy(&ip6->saddr, &msg->target, 16);
    ip6->hop_limit = NDP_HOP_LIMIT;
    ip6->payload_len = bpf_htons(len);

    msg->icmph.icmp6_type = NDISC_NEIGHBOUR_ADVERTISEMENT;
    msg->icmph.icmp6_code = 0;
    msg->icmph.icmp6_cksum = 0;
    msg->icmph.icmp6_dataun.un_data32[0] = 0;
    msg->icmph.icmp6_dataun.un_data8[0] = flags;
}

static __always_inline int answer_solicitation(struct cursor *c, __u32 ifindex, struct ethhdr *eth, struct ipv6hdr *ip6) {
    if (c->cur + NDP_BARE_MSG_LEN > c->end) {
        return 0;
    }

    struct ndisc_nd_msg *msg = c->cur;

    if (msg->icmph.icmp6_type != NDISC_NEIGHBOUR_SOLICITATION) {
        return 0;
    }

    if (msg->icmph.icmp6_code != 0) {
        return 0;
    }

    if (address_is_unspecified(&ip6->saddr)) {
        return 0;
    }

    struct ndp_response_key key;

    __builtin_memset(&key, 0, sizeof(key));
    key.ifindex = ifindex;
    __builtin_memcpy(key.addr, &msg->target, 16);

    struct ndp_response *response = bpf_map_lookup_elem(&ndp_responses, &key);
    if (response == NULL) {
        return 0;
    }

    if (c->cur + NDP_MSG_LEN <= c->end) {
        struct ndisc_opt *opt = c->cur + sizeof(struct ndisc_nd_msg);

        write_neighbour_advertisement(eth, ip6, msg, response, NDP_MSG_LEN);

        opt->type = NDISC_OPT_TARGET_LL_ADDR;
        opt->length = 1;
        __builtin_memcpy(opt->data, response->mac, 6);

        msg->icmph.icmp6_cksum = icmp6_checksum(&ip6->saddr, &ip6->daddr, msg, NDP_MSG_LEN);

        return 1;
    }

    write_neighbour_advertisement(eth, ip6, msg, response, NDP_BARE_MSG_LEN);

    msg->icmph.icmp6_cksum = icmp6_checksum(&ip6->saddr, &ip6->daddr, msg, NDP_BARE_MSG_LEN);

    return 1;
}

SEC("tcx/ingress")
int ndp_responder(struct __sk_buff *skb) {
    struct cursor c;
    cursor_from_skb(&c, skb);

    struct ethhdr *eth;
    struct ipv6hdr *ip6;

    if (!parse_ndp_request(&c, &eth, &ip6)) {
        return TCX_NEXT;
    }

    if (!answer_solicitation(&c, skb->ifindex, eth, ip6)) {
        return TCX_NEXT;
    }

    return bpf_redirect(skb->ifindex, 0);
}

SEC("tcx/egress")
int ndp_responder_egress(struct __sk_buff *skb) {
    struct cursor c;
    cursor_from_skb(&c, skb);

    struct ethhdr *eth;
    struct ipv6hdr *ip6;

    if (!parse_ndp_request(&c, &eth, &ip6)) {
        return TCX_NEXT;
    }

    if (!answer_solicitation(&c, skb->ifindex, eth, ip6)) {
        return TCX_NEXT;
    }

    return bpf_redirect(skb->ifindex, BPF_F_INGRESS);
}

char __license[] SEC("license") = "Dual MIT/GPL";
