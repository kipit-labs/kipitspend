package groups

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/money"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
)

// ErrEntry names the field in params.field.
var ErrEntry = domain.Coded(domain.ErrInvalid, "invalid_group_entry", "a group's entry needs a kind, a date, an amount, and the members it names")

// EntryInput is a group's entry as typed. For are the members a spent entry is for, all of them when empty.
type EntryInput struct {
	Kind       domain.GroupEntryKind `json:"kind"`
	Date       string                `json:"date"`
	Amount     int64                 `json:"amount"`
	CategoryID string                `json:"categoryId"`
	Note       string                `json:"note"`
	MemberID   string                `json:"memberId"`
	ToMemberID string                `json:"toMemberId"`
	For        []string              `json:"for"`
	// RuleID shares a spent entry by the group's rule instead of the weights ("" for them).
	RuleID string `json:"ruleId"`
}

// Entries are the group's entries, newest first, and its summary.
type Entries struct {
	Entries []domain.GroupEntry `json:"entries"`
	Summary Summary             `json:"summary"`
}

// Entries are the group's entries and summary: all of them for month "", else the month's (YYYY-MM, MonthOf).
func (s *Service) Entries(ctx context.Context, user, group, month string) (Entries, error) {
	if month != "" && !isMonth(month) {
		return Entries{}, invalid("month")
	}
	g, err := s.repo.GetGroup(ctx, user, group)
	if err != nil {
		return Entries{}, err
	}
	es, err := s.entries.ListGroupEntries(ctx, user, group)
	if err != nil {
		return Entries{}, err
	}
	if month != "" {
		es, sum := MonthOf(g.Members, es, month)
		return Entries{Entries: es, Summary: sum}, nil
	}
	return Entries{Entries: es, Summary: Summarize(g.Members, es)}, nil
}

// AddEntry adds an entry to the group, and the entries of their own it writes for the members it names.
func (s *Service) AddEntry(ctx context.Context, user, group string, in EntryInput) (domain.GroupEntry, error) {
	return s.putEntry(ctx, user, group, ids.New(), in)
}

// PutEntry replaces the group's entry of id; its shares follow the members' parts as they are now.
func (s *Service) PutEntry(ctx context.Context, user, group, id string, in EntryInput) (domain.GroupEntry, error) {
	if _, err := s.entries.GetGroupEntry(ctx, user, group, id); err != nil {
		return domain.GroupEntry{}, err
	}
	return s.putEntry(ctx, user, group, id, in)
}

// putEntry saves the entry of id; an edit keeps who made it and when (the store does).
func (s *Service) putEntry(ctx context.Context, user, group, id string, in EntryInput) (domain.GroupEntry, error) {
	g, err := s.repo.GetGroup(ctx, user, group)
	if err != nil {
		return domain.GroupEntry{}, err
	}
	e, err := s.check(ctx, user, g, in)
	if err != nil {
		return domain.GroupEntry{}, err
	}
	e.ID, e.CreatedBy, e.UpdatedAt = id, user, s.clock.Now()
	e.CreatedAt = e.UpdatedAt
	mirrors, err := s.mirrors(ctx, g, e)
	if err != nil {
		return domain.GroupEntry{}, err
	}
	return s.entries.PutGroupEntry(ctx, user, group, e, mirrors)
}

func (s *Service) DeleteEntry(ctx context.Context, user, group, id string) error {
	return s.entries.DeleteGroupEntry(ctx, user, group, id)
}

// check checks in as an entry of g; a spent one gets its shares.
func (s *Service) check(ctx context.Context, user string, g domain.Group, in EntryInput) (domain.GroupEntry, error) {
	e := domain.GroupEntry{Kind: in.Kind, Date: in.Date, Amount: in.Amount, CategoryID: in.CategoryID,
		Note: strings.TrimSpace(in.Note), MemberID: in.MemberID, ToMemberID: in.ToMemberID}
	isMember := func(id string) bool {
		return slices.ContainsFunc(g.Members, func(m domain.Member) bool { return m.ID == id })
	}
	switch {
	case !slices.Contains([]domain.GroupEntryKind{domain.PutIn, domain.Spent, domain.Transfer}, e.Kind):
		return e, entryErr("kind")
	case in.Date == "" || !isDate(in.Date):
		return e, entryErr("date")
	case e.Amount < 1 || e.Amount > money.MaxAmount:
		return e, entries.ErrAmount
	case utf8.RuneCountInString(e.Note) > entries.MaxNote:
		return e, entryErr("note")
	case e.MemberID != "" && !isMember(e.MemberID):
		return e, entryErr("memberId")
	}
	switch e.Kind {
	case domain.PutIn:
		if e.MemberID == "" {
			return e, entryErr("memberId")
		}
		e.CategoryID, e.ToMemberID = "", ""
	case domain.Transfer:
		if !isMember(e.ToMemberID) || e.ToMemberID == e.MemberID {
			return e, entryErr("toMemberId")
		}
		e.CategoryID = ""
	case domain.Spent:
		e.ToMemberID = ""
		cs, err := s.repo.GroupCategories(ctx, user, g.ID)
		if err != nil {
			return e, err
		}
		if !slices.ContainsFunc(cs, func(c domain.GroupCategory) bool { return c.ID == e.CategoryID }) {
			return e, entryErr("categoryId")
		}
		shares, ok := split(g.Members, e.Amount, in.For)
		if in.RuleID != "" {
			r, err := s.rule(ctx, user, g.ID, in.RuleID, e.MemberID)
			if err != nil {
				return e, err
			}
			e.RuleID = r.ID
			shares, ok = byRule(g.Members, e.Amount, in.For, e.MemberID, r)
		}
		if !ok {
			return e, entryErr("for")
		}
		e.Shares = shares
	}
	return e, nil
}

// rule is the group's rule of id for an entry paid by payer.
func (s *Service) rule(ctx context.Context, user, group, id, payer string) (domain.Rule, error) {
	rs, err := s.repo.Rules(ctx, user, group)
	if err != nil {
		return domain.Rule{}, err
	}
	i := slices.IndexFunc(rs, func(r domain.Rule) bool { return r.ID == id })
	switch {
	case i < 0:
		return domain.Rule{}, entryErr("ruleId")
	case payer == "":
		return domain.Rule{}, ErrRulePayer
	}
	return rs[i], nil
}

// split shares amount among the members of ids (all for none) by their weights, in the members' order; false for an
// id twice or of nobody.
func split(members []domain.Member, amount int64, ids []string) ([]domain.Share, bool) {
	var on []domain.Member
	for _, m := range members {
		if len(ids) == 0 || slices.Contains(ids, m.ID) {
			on = append(on, m)
		}
	}
	if len(on) == 0 || len(ids) > 0 && len(on) != len(ids) {
		return nil, false
	}
	weights := make([]int64, len(on))
	for i, m := range on {
		weights[i] = m.Weight
	}
	out := make([]domain.Share, len(on))
	for i, a := range money.Split(amount, weights) {
		out[i] = domain.Share{MemberID: on[i].ID, Amount: a}
	}
	return out, true
}

// mirrors are the entries of their own e writes for the people it names: an expense for what one puts in (or pays
// for the group, or pays another), an income for what one gets back.
func (s *Service) mirrors(ctx context.Context, g domain.Group, e domain.GroupEntry) ([]domain.Mirror, error) {
	var out []domain.Mirror
	for _, side := range []struct {
		member string
		kind   domain.Kind
	}{{e.MemberID, domain.Expense}, {e.ToMemberID, domain.Income}} {
		i := slices.IndexFunc(g.Members, func(m domain.Member) bool { return m.ID == side.member })
		if side.member == "" || i < 0 || g.Members[i].UserID == "" {
			continue
		}
		own, ok, err := s.own(ctx, g, g.Members[i].UserID, side.kind, e)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, domain.Mirror{Owner: g.Members[i].UserID, Entry: own})
		}
	}
	return out, nil
}

// own is the entry of user's own for e: in their category for the group (their Shared one by default) or, got back,
// their Other income; in their home currency with their rate for the group, else the last they used. Without a
// rate, none (false): setting one writes it.
func (s *Service) own(ctx context.Context, g domain.Group, user string, kind domain.Kind, e domain.GroupEntry) (domain.Entry, bool, error) {
	u, err := s.users.GetUser(ctx, user)
	if err != nil {
		return domain.Entry{}, false, err
	}
	mine, err := s.repo.Mine(ctx, user, g.ID)
	if err != nil {
		return domain.Entry{}, false, err
	}
	rate := ""
	if g.Currency != u.HomeCurrency {
		rate = mine.Rate
		if rate == "" {
			rate, err = s.ledger.LastRate(ctx, user, g.Currency, u.HomeCurrency)
			if domain.IsKind(err, domain.ErrNotFound) {
				return domain.Entry{}, false, nil
			}
			if err != nil {
				return domain.Entry{}, false, err
			}
		}
	}
	category := mine.CategoryID
	if kind == domain.Income || category == "" {
		category, err = s.ownCategory(ctx, u, kind)
		if err != nil {
			return domain.Entry{}, false, err
		}
	}
	note := g.Name
	if e.Note != "" {
		note += " · " + e.Note
	}
	if r := []rune(note); len(r) > entries.MaxNote {
		note = string(r[:entries.MaxNote])
	}
	own, err := entries.Make(u.HomeCurrency, entries.Input{Kind: kind, Date: e.Date, Amount: e.Amount, Currency: g.Currency, Rate: rate,
		CategoryID: category, Note: note})
	if err != nil {
		return domain.Entry{}, false, err
	}
	own.ID, own.CreatedAt, own.UpdatedAt = ids.New(), e.UpdatedAt, e.UpdatedAt
	return own, true, nil
}

// sharedNames are the names of the Shared category, in each language.
var sharedNames = map[string]string{"en": "Shared", "fr": "Commun"}

// ownCategory is u's Shared expense category, made the first time, or their Other income one.
func (s *Service) ownCategory(ctx context.Context, u domain.User, kind domain.Kind) (string, error) {
	cs, err := s.cats.List(ctx, domain.PersonalAccess(u))
	if err != nil {
		return "", err
	}
	for _, c := range cs {
		if c.Kind != kind {
			continue
		}
		if kind == domain.Income && c.Other || kind == domain.Expense && isShared(c.Name) {
			return c.ID, nil
		}
	}
	name, ok := sharedNames[u.Language]
	if !ok {
		name = sharedNames["en"]
	}
	c, err := s.cats.Create(ctx, domain.PersonalAccess(u), categories.New{Kind: domain.Expense, Name: name, Icon: "hand-coins", Colour: "#8b5cf6"})
	return c.ID, err
}

func isShared(name string) bool {
	for _, n := range sharedNames {
		if strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}

// resync writes again the entries of user's own every entry of the group writes: after their category or rate, the
// group's name, or who a guest is changed.
func (s *Service) resync(ctx context.Context, user string, g domain.Group) error {
	es, err := s.entries.ListGroupEntries(ctx, user, g.ID)
	if err != nil {
		return err
	}
	var own []domain.Entry
	for _, e := range es {
		ms, err := s.mirrors(ctx, g, e)
		if err != nil {
			return err
		}
		for _, m := range ms {
			if m.Owner == user {
				m.Entry.GroupEntryID = e.ID
				own = append(own, m.Entry)
			}
		}
	}
	return s.entries.SetMirrors(ctx, user, g.ID, own)
}

func entryErr(field string) error {
	err := *ErrEntry
	err.Params = map[string]any{"field": field}
	return &err
}
