package domain

import "context"

// PaymentMethod is how a person pays: a card, cash, an account. Archived, it leaves the choices but keeps its entries.
type PaymentMethod struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Icon     string `json:"icon"` // a lucide icon's name
	Position int    `json:"position"`
	Archived bool   `json:"archived"`
}

// PaymentMethodRepository keeps each person's payment methods. Every method takes the owner: another's is ErrNotFound.
type PaymentMethodRepository interface {
	// ListMethods are the owner's methods, archived ones too, by position.
	ListMethods(ctx context.Context, owner string) ([]PaymentMethod, error)
	GetMethod(ctx context.Context, owner, id string) (PaymentMethod, error)
	// CreateMethod adds m last and returns it; ErrConflict for a name the owner has.
	CreateMethod(ctx context.Context, owner string, m PaymentMethod) (PaymentMethod, error)
	// UpdateMethod saves m's name, icon and archived; ErrConflict for a name the owner has.
	UpdateMethod(ctx context.Context, owner string, m PaymentMethod) error
}
