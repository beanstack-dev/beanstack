package bpf

//go:generate go tool bpf2go -target amd64 proxy proxy.c
//go:generate go tool bpf2go -target amd64 peer peer.c
