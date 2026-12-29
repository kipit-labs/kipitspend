package groups

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/money"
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
	// Sent is a new entry's; PutEntry ignores it.
	entries.Sent
}

// Entries are the group's entries, newest first, and its summary.
type Entries struct {
	Entries []domain.GroupEntry `json:"entries"`
	Summary Summary             `json:"summary"`
}

// Entries are the group's entries and summary: all of them for month "", else the month's (YYYY-MM, MonthOf).
func (s *Service) Entries(ctx context.Context, ac domain.Access, month string) (Entries, error) {
	user, group, err := in(ac, domain.Viewer)
	if err != nil {
		return Entries{}, err
	}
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

// Entry is the group's entry of id.
func (s *Service) Entry(ctx context.Context, ac domain.Access, id string) (domain.GroupEntry, error) {
	user, group, err := in(ac, domain.Viewer)
	if err != nil {
		return domain.GroupEntry{}, err
	}
	return s.entries.GetGroupEntry(ctx, user, group, id)
}

// AddEntry adds an entry to the group, once for its key.
func (s *Service) AddEntry(ctx context.Context, ac domain.Access, e EntryInput) (domain.GroupEntry, error) {
	user, group, err := in(ac, domain.Editor)
	if err != nil {
		return domain.GroupEntry{}, err
	}
	return entries.AddOnce(ctx, e.Sent, s.entries, ac,
		func(id string) (domain.GroupEntry, error) { return s.entries.GetGroupEntry(ctx, user, group, id) },
		func() (domain.GroupEntry, error) { return s.putEntry(ctx, user, group, ids.New(), e) })
}

// PutEntry replaces the group's entry of id; its shares follow the members' parts as they are now.
func (s *Service) PutEntry(ctx context.Context, ac domain.Access, id string, e EntryInput) (domain.GroupEntry, error) {
	user, group, err := in(ac, domain.Editor)
	if err != nil {
		return domain.GroupEntry{}, err
	}
	if _, err := s.entries.GetGroupEntry(ctx, user, group, id); err != nil {
		return domain.GroupEntry{}, err
	}
	e.Sent = entries.Sent{}
	return s.putEntry(ctx, user, group, id, e)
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
	e.CreatedAt, e.Key = e.UpdatedAt, in.Key
	return s.entries.PutGroupEntry(ctx, user, group, e)
}

func (s *Service) DeleteEntry(ctx context.Context, ac domain.Access, id string) error {
	user, group, err := in(ac, domain.Editor)
	if err != nil {
		return err
	}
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
		if !slices.ContainsFunc(cs, func(c domain.Category) bool { return c.ID == e.CategoryID }) {
			return e, entryErr("categoryId")
		}
		var r *domain.Rule
		if in.RuleID != "" {
			rule, err := s.rule(ctx, user, g.ID, in.RuleID, e.MemberID)
			if err != nil {
				return e, err
			}
			e.RuleID, r = rule.ID, &rule
		}
		shares, ok := Shares(g.Members, e.Amount, in.For, e.MemberID, r)
		if !ok {
			return e, entryErr("for")
		}
		e.Shares = shares
	}
	return e, nil
}

// Shares is what each of members owes of a spent amount paid by payer ("" the pot), for the members of ids (all for
// none): by r when there is one (it needs a payer), else by their weights. In the members' order; false for an id twice
// or of nobody, or nobody but the payer by a rule.
func Shares(members []domain.Member, amount int64, ids []string, payer string, r *domain.Rule) ([]domain.Share, bool) {
	if r != nil {
		return byRule(members, amount, ids, payer, *r)
	}
	return split(members, amount, ids)
}

// CheckTemplate checks in as a spent entry an editor of ac's shared space could add, nothing stored: a template's.
func (s *Service) CheckTemplate(ctx context.Context, ac domain.Access, e EntryInput) (domain.GroupEntry, error) {
	user, group, err := in(ac, domain.Editor)
	if err != nil {
		return domain.GroupEntry{}, err
	}
	if e.Kind != domain.Spent {
		return domain.GroupEntry{}, entryErr("kind")
	}
	g, err := s.repo.GetGroup(ctx, user, group)
	if err != nil {
		return domain.GroupEntry{}, err
	}
	return s.check(ctx, user, g, e)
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

func entryErr(field string) error {
	err := *ErrEntry
	err.Params = map[string]any{"field": field}
	return &err
}
