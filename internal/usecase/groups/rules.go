package groups

import (
	"context"
	"slices"
	"strings"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/money"
)

const (
	// MaxRules is how many rules a group has at most.
	MaxRules = 20
	// MaxBrackets is how many brackets a rule has at most.
	MaxBrackets = 10
)

var (
	// ErrRule names the field in params.field.
	ErrRule = domain.Coded(domain.ErrInvalid, "invalid_rule", "a rule needs a name and 1 to 10 brackets going up, each from 0 to 100 %, the last one open")
	// ErrRulePayer is a spent entry by a rule paid from the pot: the rest of it is nobody's.
	ErrRulePayer = domain.Coded(domain.ErrInvalid, "rule_needs_payer", "an expense shared by a rule needs a member who paid it")
)

// RuleInput is a rule as typed.
type RuleInput struct {
	Name     string           `json:"name"`
	Brackets []domain.Bracket `json:"brackets"`
	Default  bool             `json:"default"`
}

func (s *Service) Rules(ctx context.Context, ac domain.Access) ([]domain.Rule, error) {
	user, group, err := in(ac, domain.Viewer)
	if err != nil {
		return nil, err
	}
	return s.repo.Rules(ctx, user, group)
}

func (s *Service) AddRule(ctx context.Context, ac domain.Access, ri RuleInput) (domain.Rule, error) {
	user, group, err := s.owner(ac)
	if err != nil {
		return domain.Rule{}, err
	}
	rs, err := s.repo.Rules(ctx, user, group)
	if err != nil {
		return domain.Rule{}, err
	}
	if len(rs) >= MaxRules {
		return domain.Rule{}, ruleErr("rules")
	}
	return s.putRule(ctx, user, group, ids.New(), ri)
}

// PutRule replaces the group's rule of id; the entries shared by it keep their shares until they are edited.
func (s *Service) PutRule(ctx context.Context, ac domain.Access, id string, ri RuleInput) (domain.Rule, error) {
	user, group, err := s.owner(ac)
	if err != nil {
		return domain.Rule{}, err
	}
	rs, err := s.repo.Rules(ctx, user, group)
	if err != nil {
		return domain.Rule{}, err
	}
	if !slices.ContainsFunc(rs, func(r domain.Rule) bool { return r.ID == id }) {
		return domain.Rule{}, domain.ErrNotFound
	}
	return s.putRule(ctx, user, group, id, ri)
}

func (s *Service) putRule(ctx context.Context, user, group, id string, in RuleInput) (domain.Rule, error) {
	r := domain.Rule{ID: id, Name: strings.TrimSpace(in.Name), Brackets: in.Brackets, Default: in.Default}
	if !validName(r.Name) {
		return domain.Rule{}, ruleErr("name")
	}
	if !validBrackets(r.Brackets) {
		return domain.Rule{}, ruleErr("brackets")
	}
	return s.repo.PutRule(ctx, user, group, r)
}

func (s *Service) DeleteRule(ctx context.Context, ac domain.Access, id string) error {
	user, group, err := s.owner(ac)
	if err != nil {
		return err
	}
	return s.repo.DeleteRule(ctx, user, group, id)
}

// validBrackets: 1 to MaxBrackets, limits going up within an amount, only the last one open, each 0 to 100 %.
func validBrackets(bs []domain.Bracket) bool {
	if len(bs) == 0 || len(bs) > MaxBrackets {
		return false
	}
	var prev int64
	for i, b := range bs {
		last := i == len(bs)-1
		if b.BP < 0 || b.BP > 10000 || last != (b.UpTo == 0) || !last && (b.UpTo <= prev || b.UpTo > money.MaxAmount) {
			return false
		}
		prev = b.UpTo
	}
	return true
}

// byRule shares amount by r: the members of ids (all for none) but payer owe r's part, split by their weights; the
// payer's part is the rest. In the members' order; false for an id twice or of nobody, or nobody but the payer.
func byRule(members []domain.Member, amount int64, ids []string, payer string, r domain.Rule) ([]domain.Share, bool) {
	others := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return id == payer })
	if len(ids) == 0 {
		for _, m := range members {
			if m.ID != payer {
				others = append(others, m.ID)
			}
		}
	}
	if len(others) == 0 || slices.Contains(ids, payer) && len(others) != len(ids)-1 {
		return nil, false
	}
	bs := make([]money.Bracket, len(r.Brackets))
	for i, b := range r.Brackets {
		bs[i] = money.Bracket(b)
	}
	owed := money.Tiered(amount, bs)
	theirs, ok := split(members, owed, others)
	if !ok {
		return nil, false
	}
	out := make([]domain.Share, 0, len(theirs)+1)
	for _, m := range members {
		if m.ID == payer {
			out = append(out, domain.Share{MemberID: payer, Amount: amount - owed})
		} else if i := slices.IndexFunc(theirs, func(sh domain.Share) bool { return sh.MemberID == m.ID }); i >= 0 {
			out = append(out, theirs[i])
		}
	}
	return out, true
}

func ruleErr(field string) error {
	err := *ErrRule
	err.Params = map[string]any{"field": field}
	return &err
}
