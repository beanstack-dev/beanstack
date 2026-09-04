//go:build ignore

#include <linux/bpf.h>
#include <linux/if_ether.h>
#include <linux/ip.h>
#include <linux/ipv6.h>
#include <linux/icmpv6.h>
#include <linux/tcp.h>
#include <linux/udp.h>
#include <linux/pkt_cls.h>
#include <netinet/ip6.h>
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_endian.h>

struct arphdr
{
    __u16 ar_hrd; /* Format of hardware address.  */
    __u16 ar_pro; /* Format of protocol address.  */
    __u8 ar_hln;  /* Length of hardware address.  */
    __u8 ar_pln;  /* Length of protocol address.  */
    __u16 ar_op;  /* ARP opcode (command).  */
} __attribute__((packed));

struct arpdata {
    __u8 sha[6];
    __u32 spa;
    __u8 tha[6];
    __u32 tpa;
} __attribute__((packed));

struct ipv6ext {
    struct ip6_hbh *hbh;
    struct ip6_rthdr *rthdr;
    struct ip6_frag *frag;
    struct ip6_dest *dest;
};

#define NEXTHDR_ICMP6 58

#define NDP_HOP_LIMIT 255

#define NDISC_ROUTER_SOLICITATION	    133
#define NDISC_ROUTER_ADVERTISEMENT	    134
#define NDISC_NEIGHBOUR_SOLICITATION	135
#define NDISC_NEIGHBOUR_ADVERTISEMENT	136
#define NDISC_REDIRECT			        137

#define NDISC_OPT_SOURCE_LL_ADDR 1
#define NDISC_OPT_TARGET_LL_ADDR 2

struct ndisc_nd_msg {
    struct icmp6hdr	icmph;
    struct in6_addr	target;
};

struct ndisc_tl {
    __u8 type;
    __u8 length;
};

struct ndisc_opt {
    __u8 type;
    __u8 length;
    __u8 data[];
};


struct ndisc_opts {
    struct ndisc_opt *ll_addr;
};

static __always_inline void map_ipv4(__be32 addr, __u8 out[16]) {
    __builtin_memset(out, 0, 16);
    out[10] = 0xff;
    out[11] = 0xff;
    __builtin_memcpy(out + 12, &addr, 4);
}

struct cursor {
    void * cur;
    void * end;
};

static void __always_inline cursor_from_xdp_md(struct cursor *c, struct xdp_md *ctx) {
    c->cur = (void *)(long)ctx->data;
    c->end = (void *)(long)ctx->data_end;
}

static void __always_inline cursor_from_skb(struct cursor *c, struct __sk_buff *skb) {
    c->cur = (void *)(long)skb->data;
    c->end = (void *)(long)skb->data_end;
}

#define PARSE_HDR(cursor, header) ({ \
    header = (cursor)->cur; \
    (cursor)->cur += sizeof(*header); \
    if ((cursor)->cur > (cursor)->end) { \
        return 0; \
    } \
})


static int __always_inline parse_eth(struct cursor *c, struct ethhdr **hdr) {
    PARSE_HDR(c, *hdr);
    return 1;
}

static int __always_inline parse_arp(struct cursor *c, struct arphdr **hdr) {
    PARSE_HDR(c, *hdr);
    return 1;
}

static int __always_inline parse_arpdata(struct cursor *c, struct arpdata **data) {
    PARSE_HDR(c, *data);
    return 1;
}

static int __always_inline parse_ipv4(struct cursor *c, struct iphdr **hdr) {
    PARSE_HDR(c, *hdr);

    c->cur += (*hdr)->ihl * 4 - sizeof(**hdr);

    if (c->cur > c->end) {
        return 0;
    }

    return 1;
}

static int __always_inline parse_udp(struct cursor *c, struct udphdr **hdr) {
    PARSE_HDR(c, *hdr);
    return 1;
}

static int __always_inline parse_ipv6(struct cursor *c, struct ipv6hdr **hdr, int parse_ext, struct ipv6ext *ext, __u8 *nexthdr) {
    PARSE_HDR(c, *hdr);

    if (parse_ext == 0) {
        return 1;
    }

    __u8 next = (*hdr)->nexthdr;
    int resolved = 0;

    for (int i = 0; i < 4; i++) { // bounded loop to make the verifier happy
        if (next == 0) {
            struct ip6_hbh *hbh;
            PARSE_HDR(c, hbh);

            c->cur += (hbh->ip6h_len + 1) * 8 - sizeof(*hbh);

            if (c->cur > c->end) {
                return 0;
            }

            if (ext != NULL) {
                ext->hbh = hbh;
            }

            next = hbh->ip6h_nxt;
        } else if (next == 43) {
            struct ip6_rthdr *rthdr;
            PARSE_HDR(c, rthdr);

            c->cur += (rthdr->ip6r_len + 1) * 8 - sizeof(*rthdr);

            if (c->cur > c->end) {
                return 0;
            }

            if (ext != NULL) {
                ext->rthdr = rthdr;
            }

            next = rthdr->ip6r_nxt;
        } else if (next == 44) {
            struct ip6_frag *frag;
            PARSE_HDR(c, frag);

            if (ext != NULL) {
                ext->frag = frag;
            }

            next = frag->ip6f_nxt;
        } else if (next == 60) {
            struct ip6_dest *dest;
            PARSE_HDR(c, dest);

            c->cur += (dest->ip6d_len + 1) * 8 - sizeof(*dest);

            if (c->cur > c->end) {
                return 0;
            }

            if (ext != NULL) {
                ext->dest = dest;
            }

            next = dest->ip6d_nxt;
        } else {
            resolved = 1;
            break;
        }
    }

    if (!resolved) {
        return 0;
    }

    if (nexthdr != NULL) {
        *nexthdr = next;
    }

    return 1;
}

static int __always_inline parse_icmp6(struct cursor *c, struct icmp6hdr **hdr) {
    PARSE_HDR(c, *hdr);
    return 1;
}

static int __always_inline parse_ndp(struct cursor *c, struct ethhdr **eth, struct ipv6hdr **ip6) {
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

static int __always_inline parse_ndisc_nd_msg(struct cursor *c, struct ndisc_nd_msg **msg, struct ndisc_opts *opts) {
    PARSE_HDR(c, *msg);
    if ((*msg)->icmph.icmp6_type != NDISC_NEIGHBOUR_SOLICITATION && (*msg)->icmph.icmp6_type != NDISC_NEIGHBOUR_ADVERTISEMENT) {
        return 0;
    }

    if ((*msg)->icmph.icmp6_code != 0) {
        return 0;
    }

    for (int i = 0; i < 5; i++) {
        if (c->cur + sizeof(struct ndisc_tl) > c->end) {
            return 1;
        }

        struct ndisc_tl *tl = c->cur;

        if (tl->length == 0) {
            return 0;
        }

        void *next = c->cur + tl->length * 8;

        if (next > c->end) {
            return 0;
        }

        if (
            opts != NULL && (
                ((*msg)->icmph.icmp6_type == NDISC_NEIGHBOUR_SOLICITATION && tl->type == NDISC_OPT_SOURCE_LL_ADDR) ||
                ((*msg)->icmph.icmp6_type == NDISC_NEIGHBOUR_ADVERTISEMENT && tl->type == NDISC_OPT_TARGET_LL_ADDR)
            )
        ) {
            opts->ll_addr = (struct ndisc_opt*) tl;
        }

        c->cur = next;
    }

    return 1;
}

static __always_inline __wsum stamp_ipv6_daddr(struct __sk_buff *skb, struct ethhdr *eth, struct ipv6hdr *ip6, __u8 base[16], __u8 mac[6]) {
    __u8 old_daddr[16];
    __builtin_memcpy(old_daddr, &ip6->daddr, 16);

    __u8 new_daddr[16];
    __builtin_memcpy(new_daddr, base, 16);
    __builtin_memcpy(new_daddr + 6, eth->h_source, 6);

    __u32 ifindex = bpf_htonl(skb->ifindex);
    __builtin_memcpy(new_daddr + 12, &ifindex, 4);

    __builtin_memcpy(&ip6->daddr, new_daddr, 16);
    __builtin_memcpy(eth->h_dest, mac, 6);
    __builtin_memcpy(eth->h_source, mac, 6);

    return bpf_csum_diff((__be32 *)old_daddr, 16, (__be32 *)new_daddr, 16, 0);
}

static __always_inline __u32 stamped_ifindex(struct ipv6hdr *ip6) {
    __u32 stamped;
    __builtin_memcpy(&stamped, ip6->saddr.in6_u.u6_addr8 + 12, 4);

    return bpf_ntohl(stamped);
}

static __always_inline __wsum unstamp_ipv6_saddr(struct ethhdr *eth, struct ipv6hdr *ip6, __u8 saddr[16], __u8 mac[6]) {
    __u8 old_saddr[16];
    __builtin_memcpy(old_saddr, &ip6->saddr, 16);

    __builtin_memcpy(&ip6->saddr, saddr, 16);
    __builtin_memcpy(eth->h_dest, old_saddr + 6, 6);
    __builtin_memcpy(eth->h_source, mac, 6);

    return bpf_csum_diff((__be32 *)old_saddr, 16, (__be32 *)saddr, 16, 0);
}

#undef PARSE_HDR
