// Package dep is imported by the test data.
package dep

type Client struct{}

func (*Client) Close() {}

type Value struct{}

func (Value) Reset() {}

type Cache[K comparable] struct{}

func (*Cache[K]) Flush() {}

type Store interface{ Drop() }

func Connect() {}

func Register[T any]() {}
