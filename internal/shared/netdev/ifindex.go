package netdev

func Ifindex(index int) uint32 {
	return uint32(index) //nolint:gosec // The kernel hands out ifindexes as positive 32-bit ints.
}
