package categories

import "github.com/kipit-labs/kipitspend/internal/domain"

type seeded struct {
	kind    domain.Kind
	en, fr  string
	icon    string
	colour  string
	isOther bool
}

// seeds are a new person's categories, in order.
var seeds = []seeded{
	{domain.Expense, "Food", "Restaurants", "utensils", "#ff9f1c", false},
	{domain.Expense, "Groceries", "Courses", "shopping-cart", "#3dd6b0", false},
	{domain.Expense, "Transport", "Transports", "bus", "#38bdf8", false},
	{domain.Expense, "Housing", "Logement", "house", "#4f6bff", false},
	{domain.Expense, "Bills", "Factures", "receipt", "#f5c518", false},
	{domain.Expense, "Leisure", "Loisirs", "party-popper", "#ff4fa3", false},
	{domain.Expense, "Health", "Santé", "heart-pulse", "#ff6b4a", false},
	{domain.Expense, "Shopping", "Achats", "shopping-bag", "#8b5cf6", false},
	{domain.Expense, "Travel", "Voyages", "plane", "#a3e635", false},
	{domain.Expense, "Other", "Autre", "circle-ellipsis", "#e5e5ea", true},
	{domain.Income, "Salary", "Salaire", "briefcase", "#a3e635", false},
	{domain.Income, "Refund", "Remboursement", "undo-2", "#38bdf8", false},
	{domain.Income, "Gift", "Cadeau", "gift", "#ff4fa3", false},
	{domain.Income, "Other", "Autre", "circle-ellipsis", "#e5e5ea", true},
}

// seed is a new person's categories in language (English but for fr), positions counted per kind.
func seed(language string) []domain.Category {
	out := make([]domain.Category, len(seeds))
	pos := map[domain.Kind]int{}
	for i, s := range seeds {
		name := s.en
		if language == "fr" {
			name = s.fr
		}
		out[i] = domain.Category{Kind: s.kind, Name: name, Icon: s.icon, Colour: s.colour, Position: pos[s.kind], Other: s.isOther}
		pos[s.kind]++
	}
	return out
}

// GroupSeed is a new group's categories in language: a person's expense ones.
func GroupSeed(language string) []domain.GroupCategory {
	var out []domain.GroupCategory
	for _, c := range seed(language) {
		if c.Kind == domain.Expense {
			out = append(out, domain.GroupCategory{Name: c.Name, Icon: c.Icon, Colour: c.Colour, Position: c.Position})
		}
	}
	return out
}
