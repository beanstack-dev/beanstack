package c

type Builder struct{}

func (b *Builder) Where(_ string) *Builder {
	return b
}
