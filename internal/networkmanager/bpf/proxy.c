//go:build ignore

#include <linux/bpf.h>
#include <linux/if_ether.h>
#include <linux/ip.h>
#include <linux/tcp.h>
#include <linux/pkt_cls.h>
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_endian.h>

struct arphdr
  {
    unsigned short int ar_hrd;                /* Format of hardware address.  */
    unsigned short int ar_pro;                /* Format of protocol address.  */
    unsigned char ar_hln;                /* Length of hardware address.  */
    unsigned char ar_pln;                /* Length of protocol address.  */
    unsigned short int ar_op;                /* ARP opcode (command).  */
  } __attribute__((packed));

struct arpdata {
    unsigned char sha[6];
    unsigned int spa;
    unsigned char tha[6];
    unsigned int tpa;
} __attribute__((packed));

struct meta {
    __u32 mark;
} __attribute__((aligned(4)));

const __u32 marker = 0x1;


SEC("xdp")
int intercept_metadata_service(struct xdp_md* ctx) {
    void *data_end = (void *)(long)ctx->data_end;
    void *data = (void *)(long)ctx->data;
    void *cur = data;

    bpf_printk("start (cur=%d, end=%d)", cur-data, data_end-data);

    struct ethhdr *eth = cur;
    cur += sizeof(*eth);
    if (cur > data_end) {
        return XDP_ABORTED; // should just drop probably, but useful for debugging rn
    }


    bpf_printk("h_dest0=%x:%x:%x", eth->h_dest[0], eth->h_dest[1], eth->h_dest[2]);
    bpf_printk("h_dest1=%x:%x:%x", eth->h_dest[3], eth->h_dest[4], eth->h_dest[5]);
    bpf_printk("h_source0=%x:%x:%x", eth->h_source[0], eth->h_source[1], eth->h_source[2]);
    bpf_printk("h_source1=%x:%x:%x", eth->h_source[3], eth->h_source[4], eth->h_source[5]);


    if (eth->h_proto == bpf_htons(ETH_P_IP)) {
        bpf_printk("ipv4");
        // ipv4
        struct iphdr *ip = cur;
        cur += sizeof(*ip);
        if (cur > data_end) {
            bpf_printk("missing ipv4 header");
            return XDP_ABORTED; // should just drop probably, but useful for debugging rn
        }

        cur += (ip->ihl * 4 - sizeof(*ip));
        if (cur > data_end) {
            bpf_printk("broken ipv4 header");
            return XDP_ABORTED; // should just drop probably, but useful for debugging rn
        }

        if (ip->daddr != bpf_htonl(0xa9fea9fe)) { // destination address is not 169.254.169.254
            bpf_printk("destination is not metadata");
            return XDP_PASS;
        }

        bpf_printk("destination is metadata, adjusting meta pointer");

        bpf_printk("[1] data: %p, meta: %p, meta > data: %d", (void *)(long)ctx->data, (void *)(long)ctx->data_meta, (void *)(long)ctx->data_meta > (void *)(long)ctx->data);
        bpf_printk("[2] data: %d, meta: %d, meta > data: %d", ctx->data, ctx->data_meta, ctx->data_meta > ctx->data);

        int ret = bpf_xdp_adjust_meta(ctx, -(int)sizeof(struct meta));
        if (ret < 0) {
            bpf_printk("adjusting meta pointer failed: %d", ret);
            return XDP_ABORTED;
        }

        data      = (void *)(long)ctx->data;
        void *data_meta = (void *)(long)ctx->data_meta;

        struct meta *meta = data_meta;

        bpf_printk("checking pointer");
        if (data_meta + sizeof(*meta) > data) {
            bpf_printk("pointer check failed");
            return XDP_ABORTED;
        }

        bpf_printk("setting mark");
        meta->mark = marker;
        bpf_printk("mark set to %X", meta->mark);

        return XDP_PASS;
    } else if (eth->h_proto == bpf_htons(ETH_P_ARP)) {
        bpf_printk("arp");
        // arp
        struct arphdr *arp = cur;
        cur += sizeof(*arp);
        if (cur > data_end) {
            return XDP_ABORTED; // should just drop probably, but useful for debugging rn
        }

        bpf_printk("ar_hrd: %d", arp->ar_hrd);
        bpf_printk("ar_pro: %d", arp->ar_pro);
        bpf_printk("ar_hln: %d", arp->ar_hln);
        bpf_printk("ar_pln: %d", arp->ar_pln);
        bpf_printk("ar_op: %d", arp->ar_op);

        if (arp->ar_hrd != bpf_htons(1) || arp->ar_pro != bpf_htons(ETH_P_IP) || arp->ar_hln != 6 || arp->ar_pln != 4 || arp->ar_op != bpf_htons(1)) {
            return XDP_PASS;
        }

        bpf_printk("arp request (cur=%d, end=%d)", cur-data, data_end-data);

        struct arpdata *arpd = cur;
        cur += sizeof(*arpd);

        bpf_printk("cur: %d, end: %d", cur-data, data_end-data);

        if (cur > data_end) {
            return XDP_ABORTED; // should just drop probably, but useful for debugging rn
        }

        bpf_printk("tpa=%pi4 spa=%pi4", &arpd->tpa, &arpd->spa);
        bpf_printk("tha0=%x:%x:%x", arpd->tha[0], arpd->tha[1], arpd->tha[2]);
        bpf_printk("tha1=%x:%x:%x", arpd->tha[3], arpd->tha[4], arpd->tha[5]);
        bpf_printk("sha0=%x:%x:%x", arpd->sha[0], arpd->sha[1], arpd->sha[2]);
        bpf_printk("sha1=%x:%x:%x", arpd->sha[3], arpd->sha[4], arpd->sha[5]);

        if (arpd->tpa != bpf_htonl(0xa9fea9fe)) {
            bpf_printk("expected: %x, got: %x", arpd->tpa, bpf_htonl(0xa9fea9fe));
            // target is not 169.254.169.254
            return XDP_PASS;
        }

        bpf_printk("arp query to 169.254.169.254!");

        unsigned int tmp = arpd->tpa;
        arpd->tpa = arpd->spa;
        arpd->spa = tmp;

        eth->h_dest[0] = arpd->tha[0] = arpd->sha[0];
        eth->h_dest[1] = arpd->tha[1] = arpd->sha[1];
        eth->h_dest[2] = arpd->tha[2] = arpd->sha[2];
        eth->h_dest[3] = arpd->tha[3] = arpd->sha[3];
        eth->h_dest[4] = arpd->tha[4] = arpd->sha[4];
        eth->h_dest[5] = arpd->tha[5] = arpd->sha[5];

        eth->h_source[0] = arpd->sha[0] = 0x46;
        eth->h_source[1] = arpd->sha[1] = 0x4c;
        eth->h_source[2] = arpd->sha[2] = 0xd5;
        eth->h_source[3] = arpd->sha[3] = 0xfb;
        eth->h_source[4] = arpd->sha[4] = 0x7c;
        eth->h_source[5] = arpd->sha[5] = 0x71;

        arp->ar_op = bpf_htons(2);

        bpf_printk("generating response");

        bpf_printk("ar_hrd: %d", arp->ar_hrd);
        bpf_printk("ar_pro: %d", arp->ar_pro);
        bpf_printk("ar_hln: %d", arp->ar_hln);
        bpf_printk("ar_pln: %d", arp->ar_pln);
        bpf_printk("ar_op: %d", arp->ar_op);
        bpf_printk("tpa=%pi4 spa=%pi4", &arpd->tpa, &arpd->spa);
        bpf_printk("tha0=%x:%x:%x", arpd->tha[0], arpd->tha[1], arpd->tha[2]);
        bpf_printk("tha1=%x:%x:%x", arpd->tha[3], arpd->tha[4], arpd->tha[5]);
        bpf_printk("sha0=%x:%x:%x", arpd->sha[0], arpd->sha[1], arpd->sha[2]);
        bpf_printk("sha1=%x:%x:%x", arpd->sha[3], arpd->sha[4], arpd->sha[5]);

        bpf_printk("h_dest0=%x:%x:%x", eth->h_dest[0], eth->h_dest[1], eth->h_dest[2]);
        bpf_printk("h_dest1=%x:%x:%x", eth->h_dest[3], eth->h_dest[4], eth->h_dest[5]);
        bpf_printk("h_source0=%x:%x:%x", eth->h_source[0], eth->h_source[1], eth->h_source[2]);
        bpf_printk("h_source1=%x:%x:%x", eth->h_source[3], eth->h_source[4], eth->h_source[5]);

        return XDP_TX;
    }

    return XDP_PASS;
}


SEC("tcx/ingress")
int redirect_to_metadata_service(struct __sk_buff *skb) {
    void *data      = (void *)(long)skb->data;
    void *data_meta = (void *)(long)skb->data_meta;

    bpf_printk("got packet");

    struct ethhdr ethhdr;
    struct iphdr iphdr;
    int ret;

    ret = bpf_skb_load_bytes(skb, 0, &ethhdr, sizeof(ethhdr));
    if (ret) {
        bpf_printk("failed to load ethernet header: %d", ret);
        return TC_ACT_OK;
    }

    if (ethhdr.h_proto != __bpf_constant_htons(ETH_P_IP)) {
        bpf_printk("not ipv4");
        return TC_ACT_OK;
    }

    ret = bpf_skb_load_bytes(skb, ETH_HLEN,  &iphdr, sizeof(iphdr));
    if (ret) {
        bpf_printk("failed to load ipv4 header: %d", ret);
        return TC_ACT_OK;
    }

    bpf_printk("daddr: %pi4", &iphdr.daddr);

    if (data_meta >= data) {
        bpf_printk("data_meta >= data");
        return TC_ACT_OK;
    }

    struct meta *meta = data_meta;

    if (data_meta + sizeof(*meta) > data) {
        bpf_printk("data_meta + meta size >= data");
        return TC_ACT_OK;
    }

    if (meta->mark != marker) {
        bpf_printk("no mark");
        return TC_ACT_OK;
    }

    bpf_printk("mark found, redirecting");

    return bpf_redirect(22, 0);
}



char __license[] SEC("license") = "Dual MIT/GPL";