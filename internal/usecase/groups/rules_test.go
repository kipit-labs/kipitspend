package groups

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

func (w *world) Rules(context.Context, string, string) ([]domain.Rule, error) {
	return w.rules, w.err("Rules")
}
func (w *world) PutRule(_ context.Context, _, _ string, r domain.Rule) (domain.Rule, error) {
	if err := w.err("PutRule"); err != nil {
		return domain.Rule{}, err
	}
	i := slices.IndexFunc(w.rules, func(o domain.Rule) bool { return o.ID == r.ID })
	if i < 0 {
		w.rules = append(w.rules, r)
	} else {
		w.rules[i] = r
	}
	return r, nil
}
func (w *world) DeleteRule(_ context.Context, _, _, id string) error {
	w.rules = slices.DeleteFunc(w.rules, func(r domain.Rule) bool { return r.ID == id })
	return nil
}

var meals = []domain.Bracket{{UpTo: 2500, BP: 5000}, {BP: 10000}}

// A rule has a name and 1 to 10 brackets going up, each at 0 to 100 %, the last one open.
func TestRuleInput(t *testing.T) {
	s, w := newWorld()
	for want, in := range map[string]RuleInput{
		"name":     {Name: " ", Brackets: meals},
		"brackets": {Name: "Meals"},
	} {
		_, err := s.AddRule(ctx, "ana", "g", in)
		var ce *domain.Error
		if !errors.As(err, &ce) || ce.Code != "invalid_rule" || ce.Params["field"] != want {
			t.Errorf("%s: %v", want, err)
		}
	}
	for _, bs := range [][]domain.Bracket{
		{{UpTo: 2500, BP: 5000}},                          // the last isn't open
		{{BP: 5000}, {BP: 10000}},                         // one open before the last
		{{UpTo: 2500, BP: 5000}, {UpTo: 2500, BP: 0}, {}}, // not going up
		{{UpTo: 2500, BP: 10001}, {}},
		{{UpTo: 2500, BP: -1}, {}},
		{{UpTo: -5, BP: 0}, {}},
		{{UpTo: 1e13, BP: 0}, {}},
		make([]domain.Bracket, 11),
	} {
		if _, err := s.AddRule(ctx, "ana", "g", RuleInput{Name: "Meals", Brackets: bs}); err == nil {
			t.Errorf("%v taken", bs)
		}
	}
	if len(w.rules) != 0 {
		t.Fatalf("stored %v", w.rules)
	}
	r, err := s.AddRule(ctx, "ana", "g", RuleInput{Name: " Meals ", Brackets: meals, Default: true})
	if err != nil || r.ID == "" || r.Name != "Meals" || !r.Default {
		t.Fatalf("%+v, %v", r, err)
	}
	if _, err := s.PutRule(ctx, "ana", "g", "nope", RuleInput{Name: "x", Brackets: meals}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("editing no rule: %v", err)
	}
	r, err = s.PutRule(ctx, "ana", "g", r.ID, RuleInput{Name: "Half", Brackets: []domain.Bracket{{BP: 5000}}})
	if err != nil || len(w.rules) != 1 || w.rules[0].Name != "Half" || w.rules[0].Default {
		t.Fatalf("edit: %+v, %v", w.rules, err)
	}
	if err := s.DeleteRule(ctx, "ana", "g", r.ID); err != nil || len(w.rules) != 0 {
		t.Fatalf("delete: %v, %v", w.rules, err)
	}
	for i := range MaxRules {
		if _, err := s.AddRule(ctx, "ana", "g", RuleInput{Name: "r", Brackets: meals}); err != nil {
			t.Fatalf("rule %d: %v", i, err)
		}
	}
	if _, err := s.AddRule(ctx, "ana", "g", RuleInput{Name: "r", Brackets: meals}); err == nil {
		t.Fatal("one rule too many")
	}
}

// A spent entry by a rule: the others it is for owe the rule's part, split by their weights; the payer's own part is
// the rest.
func TestEntryByRule(t *testing.T) {
	s, w := newWorld()
	w.rules = []domain.Rule{{ID: "meals", Name: "Meals", Brackets: meals}}
	spent := EntryInput{Kind: domain.Spent, Date: "2027-01-15", Amount: 4000, CategoryID: "food", MemberID: "m-ana", RuleID: "meals",
		For: []string{"m-bo", "m-sam"}}
	e, err := s.AddEntry(ctx, "ana", "g", spent)
	want := []domain.Share{{MemberID: "m-ana", Amount: 1250}, {MemberID: "m-bo", Amount: 1834}, {MemberID: "m-sam", Amount: 916}}
	if err != nil || !slices.Equal(e.Shares, want) || e.RuleID != "meals" {
		t.Fatalf("family's meal: %+v, %v", e, err)
	}

	withMe := spent
	withMe.For = []string{"m-ana", "m-sam"}
	e, err = s.AddEntry(ctx, "ana", "g", withMe)
	want = []domain.Share{{MemberID: "m-ana", Amount: 1250}, {MemberID: "m-sam", Amount: 2750}}
	if err != nil || !slices.Equal(e.Shares, want) {
		t.Fatalf("the payer among them pays the rest: %+v, %v", e.Shares, err)
	}

	all := spent
	all.For = nil
	e, err = s.AddEntry(ctx, "ana", "g", all)
	want = []domain.Share{{MemberID: "m-ana", Amount: 1250}, {MemberID: "m-bo", Amount: 1834}, {MemberID: "m-sam", Amount: 916}}
	if err != nil || !slices.Equal(e.Shares, want) {
		t.Fatalf("for everyone: %+v, %v", e.Shares, err)
	}

	for want, in := range map[string]func(EntryInput) EntryInput{
		"ruleId": func(i EntryInput) EntryInput { i.RuleID = "nope"; return i },
		"for":    func(i EntryInput) EntryInput { i.For = []string{"m-ana"}; return i },
	} {
		_, err := s.AddEntry(ctx, "ana", "g", in(spent))
		var ce *domain.Error
		if !errors.As(err, &ce) || ce.Code != "invalid_group_entry" || ce.Params["field"] != want {
			t.Errorf("%s: %v", want, err)
		}
	}
	fromPot := spent
	fromPot.MemberID = ""
	_, err = s.AddEntry(ctx, "ana", "g", fromPot)
	var ce *domain.Error
	if !errors.As(err, &ce) || ce.Code != "rule_needs_payer" {
		t.Errorf("from the pot: %v", err)
	}

	putIn := EntryInput{Kind: domain.PutIn, Date: "2027-01-15", Amount: 5, MemberID: "m-ana", RuleID: "meals"}
	if e, err := s.AddEntry(ctx, "ana", "g", putIn); err != nil || e.RuleID != "" {
		t.Fatalf("a put-in has no rule: %+v, %v", e, err)
	}
	w.fail = "Rules"
	if _, err := s.AddEntry(ctx, "ana", "g", spent); !errors.Is(err, errDisk) {
		t.Fatalf("rules failing: %v", err)
	}
}
