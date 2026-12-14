package a

import (
	"example.com/b"
	"other.org/c"
)

func local() string {
	return "a"
}

func discards(filter *b.Filter, getter b.Getter, builder *c.Builder) {
	filter.WithName("x") // want `discarded result of filter.WithName`
	b.Value() // want `discarded result of b.Value`
	b.ValueAndError() // want `discarded result of b.ValueAndError`
	b.Generic(1) // want `discarded result of b.Generic`
	getter.Get() // want `discarded result of getter.Get`
	local() // want `discarded result of local`
}

func keeps(filter *b.Filter, builder *c.Builder) {
	filter = filter.WithName("x")
	_ = b.Value()
	_, _ = b.ValueAndError()
	_ = b.OnlyError()
	b.OnlyError()
	b.Nothing()
	builder.Where("x")
	_ = filter
	_ = copy([]int{}, []int{})
}
