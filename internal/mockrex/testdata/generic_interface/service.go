package generic

//go:generate mockrex

// Service defines an interface with generic types.
type Service[T any] interface {
	Get(id string) (T, error)
	Save(item T) error
}

// Result is a generic result type.
type Result[T any] struct {
	Value T
	Error error
}
