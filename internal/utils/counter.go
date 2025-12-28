package utils

type Counter struct {
	count int
}

func NewCounter() *Counter {
	return &Counter{0}
}

func (c *Counter) GetAndIncrement() int {
	currenCount := c.count
	c.count++
	return currenCount
}
