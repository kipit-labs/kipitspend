package groups

import (
	"context"
	"slices"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
)

// Money is a shared space's money as another kipit app shows it: what was spent of the budget (0 for none), where each
// member stands, and what an expense there needs.
type Money struct {
	// Space is its id here.
	Space    string `json:"space"`
	Currency string `json:"currency"`
	Budget   int64  `json:"budget"`
	Spent    int64  `json:"spent"`
	// CanAdd is whether the person may add an expense.
	CanAdd     bool            `json:"canAdd"`
	Members    []MoneyMember   `json:"members"`
	Categories []MoneyCategory `json:"categories"`
}

// MoneyMember is a member with their balance, below zero when they owe; Me is the person asking.
type MoneyMember struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Me      bool   `json:"me,omitempty"`
	Balance int64  `json:"balance"`
}

// MoneyCategory is a category an expense can take. What an archived one or none spent is only in the whole's Spent.
type MoneyCategory struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Spent int64  `json:"spent"`
}

// Expense is an expense typed in another kipit app: paid by PaidBy ("" for the person adding it), for everyone.
type Expense struct {
	Date       string `json:"date"`
	Amount     int64  `json:"amount"`
	CategoryID string `json:"categoryId"`
	Note       string `json:"note"`
	PaidBy     string `json:"paidBy"`
	// Key is a ULID of the sender's: sent again with it, the expense is added once.
	Key string `json:"key"`
}

func (s *Service) Money(ctx context.Context, ac domain.Access) (Money, error) {
	g, err := s.Get(ctx, ac)
	if err != nil {
		return Money{}, err
	}
	es, err := s.entries.ListGroupEntries(ctx, ac.User.ID, g.ID)
	if err != nil {
		return Money{}, err
	}
	cs, err := s.repo.GroupCategories(ctx, ac.User.ID, g.ID)
	if err != nil {
		return Money{}, err
	}
	sum := Summarize(g.Members, es)
	m := Money{Space: g.ID, Currency: g.Currency, Budget: g.Budget, Spent: sum.Spent, CanAdd: ac.Can(domain.Editor) == nil,
		Members: make([]MoneyMember, len(g.Members)), Categories: []MoneyCategory{}}
	for i, p := range g.Members {
		m.Members[i] = MoneyMember{ID: p.ID, Name: p.Name, Me: p.UserID == ac.User.ID, Balance: sum.Balances[i].Balance}
	}
	spent := map[string]int64{}
	for _, e := range es {
		if e.Kind == domain.Spent {
			spent[e.CategoryID] += e.Amount
		}
	}
	for _, c := range cs {
		if !c.Archived {
			m.Categories = append(m.Categories, MoneyCategory{ID: c.ID, Name: c.Name, Spent: spent[c.ID]})
		}
	}
	return m, nil
}

// AddExpense adds e as the app's own form would: by the space's default rule, if it has one.
func (s *Service) AddExpense(ctx context.Context, ac domain.Access, e Expense) (domain.GroupEntry, error) {
	g, err := s.Get(ctx, ac)
	if err != nil {
		return domain.GroupEntry{}, err
	}
	if e.PaidBy == "" {
		i := slices.IndexFunc(g.Members, func(m domain.Member) bool { return m.UserID == ac.User.ID })
		if i < 0 {
			return domain.GroupEntry{}, domain.ErrNotFound
		}
		e.PaidBy = g.Members[i].ID
	}
	in := EntryInput{Kind: domain.Spent, Date: e.Date, Amount: e.Amount, CategoryID: e.CategoryID, Note: e.Note, MemberID: e.PaidBy,
		Sent: entries.Sent{Key: e.Key}}
	if len(g.Members) > 1 { // alone, there is nobody to owe by a rule
		rs, err := s.Rules(ctx, ac)
		if err != nil {
			return domain.GroupEntry{}, err
		}
		if i := slices.IndexFunc(rs, func(r domain.Rule) bool { return r.Default }); i >= 0 {
			in.RuleID = rs[i].ID
		}
	}
	return s.AddEntry(ctx, ac, in)
}
