package store

// Store is an implementation: its method has a pointer receiver.
type Store struct{}

func (*Store) Get() {}

// Promoted is an implementation through the method of its embedded field.
type Promoted struct{ Store }

// Box is a generic implementation.
type Box[T any] struct{ v T }

func (b Box[T]) Value() T { return b.v }

// Row only holds values.
type Row struct{ ID int }

// Hidden has no exported method.
type Hidden struct{}

func (Hidden) get() {}

// Kind is not a struct.
type Kind int

func (Kind) String() string { return "" }

// Reader is an interface.
type Reader interface{ Get() }

// Alias is an alias of an implementation.
type Alias = Store

// The defining package uses its own types.
type Pool struct{ store *Store }

func Open() *Store { return &Store{} }
