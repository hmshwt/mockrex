package entity

// Order represents an order in the system.
type Order struct {
	ID        string
	UserID    string
	Amount    int64
	Status    string
	Completed bool
}
