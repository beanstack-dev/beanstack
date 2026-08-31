package bpf

//go:generate go tool bpf2go -target amd64 metadata metadata.c
//go:generate go tool bpf2go -target amd64 relay relay.c
//go:generate go tool bpf2go -target amd64 arp arp.c
//go:generate go tool bpf2go -target amd64 pass pass.c
//go:generate go tool bpf2go -target amd64 dhcpguard dhcpguard.c
//go:generate go tool bpf2go -target amd64 dhcprelay dhcprelay.c
//go:generate go tool bpf2go -target amd64 srcguard srcguard.c
//go:generate go tool bpf2go -target amd64 ndp ndp.c
