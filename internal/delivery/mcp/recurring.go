package mcp

import (
	"context"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
	"github.com/kipit-labs/kipitspend/internal/usecase/recurring"
)

type template struct {
	ID         string      `json:"id"`
	Kind       domain.Kind `json:"kind"`
	Amount     string      `json:"amount"`
	Currency   string      `json:"currency"`
	CategoryID string      `json:"categoryId"`
	Category   string      `json:"category"`
	Note       string      `json:"note"`
	Every      int         `json:"every" jsonschema:"it repeats every this many units"`
	Unit       domain.Unit `json:"unit"`
	NextDate   string      `json:"nextDate" jsonschema:"when it makes its next entry"`
	Paused     bool        `json:"paused" jsonschema:"it makes no entries until resumed"`
	MemberID   string      `json:"memberId,omitempty" jsonschema:"in a shared space, who pays; left out for the common pot"`
	For        []string    `json:"for,omitempty" jsonschema:"in a shared space, the ids of the members it is for; left out for all of them"`
	RuleID     string      `json:"ruleId,omitempty" jsonschema:"in a shared space, the rule it is shared by; left out for the weights"`
}

func templateOf(r domain.Recurring, category string) template {
	return template{ID: r.ID, Kind: r.Kind, Amount: format(r.Amount, r.Currency), Currency: r.Currency, CategoryID: r.CategoryID,
		Category: category, Note: r.Note, Every: r.Every, Unit: r.Unit, NextDate: r.NextDate, Paused: r.Paused,
		MemberID: r.MemberID, For: r.For, RuleID: r.RuleID}
}

type recurringOut struct {
	Recurring []template `json:"recurring" jsonschema:"the active ones first, by next date"`
}

func (t *tools) listRecurring(ctx context.Context, me domain.User, in spaceIn) (recurringOut, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return recurringOut{}, err
	}
	rs, err := t.Recurring.List(ctx, ac)
	if err != nil {
		return recurringOut{}, err
	}
	names, err := t.categoryNames(ctx, ac)
	if err != nil {
		return recurringOut{}, err
	}
	out := recurringOut{Recurring: make([]template, len(rs))}
	for i, r := range rs {
		out.Recurring[i] = templateOf(r, names[r.CategoryID])
	}
	return out, nil
}

type addRecurringIn struct {
	spaceIn
	Kind       domain.Kind `json:"kind" jsonschema:"expense or income; only expense in a shared space"`
	Date       string      `json:"date" jsonschema:"the first entry's, YYYY-MM-DD, in the person's time zone"`
	Every      int         `json:"every" jsonschema:"it repeats every this many units, 1 to 1000"`
	Unit       domain.Unit `json:"unit" jsonschema:"day, week or month"`
	Amount     string      `json:"amount" jsonschema:"a decimal above zero, such as 12.30"`
	Currency   string      `json:"currency,omitempty" jsonschema:"ISO 4217; the space's when left out, the only one a shared space takes"`
	Rate       string      `json:"rate,omitempty" jsonschema:"for another currency than the space's: how much one unit of it is worth in the space's currency; left out, each entry takes its date's, when the server knows it"`
	CategoryID string      `json:"categoryId" jsonschema:"one of get_space's, of the same kind"`
	MethodID   string      `json:"methodId,omitempty" jsonschema:"in the personal space, the payment method, one of get_space's"`
	Note       string      `json:"note,omitempty" jsonschema:"what it is, 200 characters at most"`
	MemberID   *string     `json:"memberId,omitempty" jsonschema:"required in a shared space: the member who pays, one of get_space's; empty when the common pot pays"`
	For        []string    `json:"for,omitempty" jsonschema:"in a shared space, the ids of the members it is for; all of them when left out"`
	RuleID     string      `json:"ruleId,omitempty" jsonschema:"in a shared space, when a member pays, one of get_space's rules to share it by, instead of the weights"`
}

type madeEntry struct {
	ID   string `json:"id"`
	Date string `json:"date"`
}

type addedRecurring struct {
	template
	Made []madeEntry `json:"made" jsonschema:"the entries due by today, made now"`
}

func (t *tools) addRecurring(ctx context.Context, me domain.User, in addRecurringIn) (addedRecurring, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return addedRecurring{}, err
	}
	personal := ac.Space.Kind == domain.Personal
	member := ""
	if in.MemberID != nil {
		member = *in.MemberID
	}
	switch {
	case personal && (member != "" || len(in.For) > 0 || in.RuleID != ""):
		return addedRecurring{}, inputError("memberId, for and ruleId are for a shared space: give its id as space")
	case !personal && in.MemberID == nil:
		return addedRecurring{}, inputError("memberId is required in a shared space: who pays, empty for the common pot")
	case !personal && in.MethodID != "":
		return addedRecurring{}, inputError("methodId is for the personal space")
	}
	if in.Currency == "" {
		in.Currency = ac.Space.Currency
	}
	amount, err := parse(in.Amount, in.Currency)
	if err != nil {
		return addedRecurring{}, err
	}
	names, err := t.categoryNames(ctx, ac)
	if err != nil {
		return addedRecurring{}, err
	}
	r, err := t.Recurring.Create(ctx, ac, recurring.Input{Input: entries.Input{Kind: in.Kind, Date: in.Date, Amount: amount,
		Currency: in.Currency, Rate: in.Rate, CategoryID: in.CategoryID, MethodID: in.MethodID, Note: in.Note},
		Every: in.Every, Unit: in.Unit, MemberID: member, For: in.For, RuleID: in.RuleID})
	if err != nil {
		return addedRecurring{}, err
	}
	r, made, err := t.Recurring.RunOne(ctx, ac, r)
	if err != nil {
		// The template is there and the hourly job makes the rest: an error would have the agent add it again.
		t.log.Warn("agent's recurring run", "err", err)
	}
	out := addedRecurring{template: templateOf(r, names[r.CategoryID]), Made: make([]madeEntry, len(made))}
	for i, e := range made {
		out.Made[i] = madeEntry{e.ID, e.Date}
	}
	return out, nil
}

type pauseIn struct {
	spaceIn
	ID     string `json:"id" jsonschema:"one of list_recurring's"`
	Paused bool   `json:"paused" jsonschema:"true pauses it, false resumes it"`
}

func (t *tools) pauseRecurring(ctx context.Context, me domain.User, in pauseIn) (template, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return template{}, err
	}
	r, err := t.Recurring.Pause(ctx, ac, in.ID, in.Paused)
	if err != nil {
		return template{}, missing(err, "no such recurring entry: list_recurring has the ids")
	}
	names, err := t.categoryNames(ctx, ac)
	return templateOf(r, names[r.CategoryID]), err
}
