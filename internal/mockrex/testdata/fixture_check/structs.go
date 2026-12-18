package fixture_check

// User represents a user in the system
type User struct {
	ID     string
	Name   string
	Email  string
	Role   string
	Active bool
}

// Product represents a product in the catalog
type Product struct {
	ID          string
	Name        string
	Price       int64
	Description string
	InStock     bool
}
