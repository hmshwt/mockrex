package simple

//go:generate mockrex

// Repo defines a simple interface with basic types.
type Repo interface {
	Get(id string) (*User, error)
	Save(u *User) error
}

// User is a simple struct.
type User struct {
	ID   string
	Name string
}
