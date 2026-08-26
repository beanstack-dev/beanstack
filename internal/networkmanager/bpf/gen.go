package bpf

//go:generate go tool bpf2go -target amd64 metadata metadata.c
//go:generate go tool bpf2go -target amd64 relay relay.c
//go:generate go tool bpf2go -target amd64 arp arp.c
