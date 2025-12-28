//go:build ignore

#include <linux/bpf.h>
#include <linux/if_ether.h>
#include <linux/ip.h>
#include <linux/tcp.h>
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

struct hdr_cursor {
	void *cur;
	void *end;
};

static __always_inline int parse_eth(struct hdr_cursor *cur, struct ethhdr **ethhdr) {
    
}


SEC("xdp")
int redirect_to_metadata_service(struct xdp_md* ctx) {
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
            return XDP_ABORTED; // should just drop probably, but useful for debugging rn
        }

        cur += (ip->ihl * 4 - sizeof(*ip));
        if (cur > data_end) {
            return XDP_ABORTED; // should just drop probably, but useful for debugging rn
        }

        if (ip->daddr != bpf_htonl(0xa9fea9fe)) { // destination address is not 169.254.169.254
            return XDP_PASS;
        }

        unsigned int csum = ~((unsigned int)ip->check);
        unsigned int oldaddr = ip->daddr;

        ip->daddr = bpf_htonl(0x01020304);
        bpf_printk("redirecting to %pi4", &ip->daddr);

        csum = bpf_csum_diff(&oldaddr, 4, &ip->daddr, 4, csum);
        csum = (csum & 0xFFFF) + (csum >> 16);
        csum = (csum & 0xFFFF) + (csum >> 16);
        ip->check = ~csum;

        // TODO: check it is actually tcp

        struct tcphdr *tcp = cur;
        cur += sizeof(*tcp);
        if (cur > data_end) {
            return XDP_ABORTED; // should just drop probably, but useful for debugging rn
        }

        bpf_printk("old tcp checksum: %x", tcp->check);

        csum = ~((unsigned int)tcp->check);
        csum = bpf_csum_diff(&oldaddr, 4, &ip->daddr, 4, csum);
        csum = (csum & 0xFFFF) + (csum >> 16);
        csum = (csum & 0xFFFF) + (csum >> 16);
        tcp->check = ~csum;

        bpf_printk("new tcp checksum: %x", tcp->check);

        return bpf_redirect(81, 0);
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

        eth->h_source[0] = arpd->sha[0] = /*0xd6*/ 0xee;
        eth->h_source[1] = arpd->sha[1] = /*0x54*/ 0x4e;
        eth->h_source[2] = arpd->sha[2] = /*0x00*/ 0x86;
        eth->h_source[3] = arpd->sha[3] = /*0x91*/ 0xbd;
        eth->h_source[4] = arpd->sha[4] = /*0x21*/ 0x60;
        eth->h_source[5] = arpd->sha[5] = /*0x6e*/ 0x0e;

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


SEC("xdp")
int redirect_from_metadata_service(struct xdp_md* ctx) {

}

char __license[] SEC("license") = "Dual MIT/GPL";