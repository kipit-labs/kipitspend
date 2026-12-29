package mcp

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/money"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
	"github.com/kipit-labs/kipitspend/internal/usecase/groups"
)

func (t *tools) addWrites(srv *mcp.Server) {
	no := false
	adds := func(name, title, description string) *mcp.Tool {
		return &mcp.Tool{Name: name, Title: title, Description: description,
			Annotations: &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no}}
	}
	add(t, srv, adds("add_entry", "Add an entry",
		"Adds an expense or an income to the person's personal space. Calling it twice adds two."), t.addEntry)
	add(t, srv, adds("add_shared_entry", "Add a shared entry",
		"Adds to a shared space an expense, money a member puts in the pot, or a payment between members. "+
			"Without ruleId an expense is shared by the members' weights, even when the space has a default rule, which the app would preselect. "+
			"Calling it twice adds two."), t.addShared)
	add(t, srv, adds("add_recurring", "Add a recurring entry",
		"Adds a template that makes an entry every so many days, weeks or months, in the personal space or a shared one. "+
			"With a first date in the past, the entries due by today are made at once: one already added by hand is then there twice, "+
			"so start from the next date instead. In a shared space, without ruleId it is shared by the members' weights, even when the space has "+
			"a default rule, which the app would preselect. Calling it twice adds two."), t.addRecurring)
	changes := func(name, title, description string) *mcp.Tool {
		tool := adds(name, title, description)
		tool.Annotations.IdempotentHint = true
		return tool
	}
	add(t, srv, changes("pause_recurring", "Pause or resume a recurring entry",
		"Pauses a template, which then makes no entries, or resumes it: from its next date after today, without the missed ones."), t.pauseRecurring)
	overwrites := true
	limits := changes("set_budget", "Set a budget",
		"Sets a space's monthly limit, on one spending category or on all spending. It takes the place of the one there, answered as was.")
	limits.Annotations.DestructiveHint = &overwrites
	add(t, srv, limits, t.setBudget)
	add(t, srv, adds("add_category", "Add a category",
		"Adds a category to a space, for when none of get_space's fits: prefer one of those, as it can't be deleted here."), t.addCategory)
	edits := func(name, title, description string) *mcp.Tool {
		tool := changes(name, title, description+" Only the fields given change. The entry as it was is answered too, to put it back if need be.")
		tool.Annotations.DestructiveHint = &overwrites
		return tool
	}
	add(t, srv, edits("update_entry", "Change an entry", "Changes an entry of the person's personal space."), t.updateEntry)
	add(t, srv, edits("update_shared_entry", "Change a shared entry",
		"Changes an entry of a shared space, but not its kind. An expense is shared again, whatever changes, by the members' weights or the rule as they are now."), t.updateShared)
}

type addIn struct {
	Kind       domain.Kind `json:"kind" jsonschema:"expense or income"`
	Date       string      `json:"date" jsonschema:"YYYY-MM-DD, in the person's time zone"`
	Amount     string      `json:"amount" jsonschema:"a decimal above zero, such as 12.30"`
	Currency   string      `json:"currency,omitempty" jsonschema:"ISO 4217; the personal space's when left out"`
	Rate       string      `json:"rate,omitempty" jsonschema:"for another currency than the space's: how much one unit of it is worth in the space's currency; left out, its date's, when the server knows it"`
	CategoryID string      `json:"categoryId" jsonschema:"one of get_space's, of the same kind"`
	MethodID   string      `json:"methodId,omitempty" jsonschema:"the payment method, one of get_space's"`
	Note       string      `json:"note,omitempty" jsonschema:"what it was, 200 characters at most"`
}

func (t *tools) addEntry(ctx context.Context, me domain.User, in addIn) (entry, error) {
	ac, err := t.access(ctx, me, "")
	if err != nil {
		return entry{}, err
	}
	if in.Currency == "" {
		in.Currency = ac.Space.Currency
	}
	amount, err := parse(in.Amount, in.Currency)
	if err != nil {
		return entry{}, err
	}
	e, err := t.Entries.Add(ctx, ac, entries.Input{Kind: in.Kind, Date: in.Date, Amount: amount, Currency: in.Currency, Rate: in.Rate,
		CategoryID: in.CategoryID, MethodID: in.MethodID, Note: in.Note})
	if err != nil {
		return entry{}, err
	}
	names, err := t.categoryNames(ctx, ac)
	return entryOf(e, ac.Space.Currency, names[e.CategoryID]), err
}

type addSharedIn struct {
	Space      string                `json:"space" jsonschema:"the shared space's id from list_spaces"`
	Kind       domain.GroupEntryKind `json:"kind" jsonschema:"spent (an expense), put_in (a member puts money in the pot) or transfer (a member or the pot pays a member)"`
	Date       string                `json:"date" jsonschema:"YYYY-MM-DD, in the person's time zone"`
	Amount     string                `json:"amount" jsonschema:"a decimal above zero, in the space's currency"`
	MemberID   string                `json:"memberId" jsonschema:"the member who paid or put in, one of get_space's; empty when the common pot paid"`
	ToMemberID string                `json:"toMemberId,omitempty" jsonschema:"for a transfer, the member who receives it"`
	CategoryID string                `json:"categoryId,omitempty" jsonschema:"for spent, an expense category of get_space's"`
	For        []string              `json:"for,omitempty" jsonschema:"for spent, the ids of the members it is for; all of them when left out"`
	RuleID     string                `json:"ruleId,omitempty" jsonschema:"for spent paid by a member, one of get_space's rules to share it by, instead of the weights"`
	Note       string                `json:"note,omitempty" jsonschema:"what it was, 200 characters at most"`
}

type share struct {
	MemberID string `json:"memberId"`
	Amount   string `json:"amount"`
}

type sharedEntry struct {
	ID         string                `json:"id"`
	Kind       domain.GroupEntryKind `json:"kind"`
	Date       string                `json:"date"`
	Amount     string                `json:"amount"`
	Currency   string                `json:"currency"`
	CategoryID string                `json:"categoryId,omitempty"`
	Note       string                `json:"note,omitempty"`
	MemberID   string                `json:"memberId,omitempty" jsonschema:"who paid or put in; left out for the common pot"`
	ToMemberID string                `json:"toMemberId,omitempty"`
	RuleID     string                `json:"ruleId,omitempty" jsonschema:"the rule it is shared by; left out for the weights"`
	Shares     []share               `json:"shares,omitempty" jsonschema:"each member's part of what was spent"`
}

func (t *tools) addShared(ctx context.Context, me domain.User, in addSharedIn) (sharedEntry, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return sharedEntry{}, err
	}
	cur := ac.Space.Currency
	amount, err := parse(in.Amount, cur)
	if err != nil {
		return sharedEntry{}, err
	}
	e, err := t.Groups.AddEntry(ctx, ac, groups.EntryInput{Kind: in.Kind, Date: in.Date, Amount: amount, CategoryID: in.CategoryID, Note: in.Note,
		MemberID: in.MemberID, ToMemberID: in.ToMemberID, For: in.For, RuleID: in.RuleID})
	if err != nil {
		return sharedEntry{}, err
	}
	return sharedOf(e, cur), nil
}

func sharedOf(e domain.GroupEntry, cur string) sharedEntry {
	out := sharedEntry{ID: e.ID, Kind: e.Kind, Date: e.Date, Amount: format(e.Amount, cur), Currency: cur, CategoryID: e.CategoryID,
		Note: e.Note, MemberID: e.MemberID, ToMemberID: e.ToMemberID, RuleID: e.RuleID}
	for _, s := range e.Shares {
		out.Shares = append(out.Shares, share{s.MemberID, format(s.Amount, cur)})
	}
	return out
}

// parse reads an amount above zero of currency.
func parse(amount, currency string) (int64, error) {
	digits, ok := money.Digits(currency)
	if !ok {
		return 0, domain.ErrUnknownCurrency
	}
	n, err := money.Parse(amount, digits)
	if err != nil || n == 0 {
		return 0, inputError(fmt.Sprintf("invalid amount %q: a decimal above zero with at most %d decimals for %s", amount, digits, currency))
	}
	return n, nil
}

// format writes an amount stored in currency, one kipitspend takes.
func format(amount int64, currency string) string {
	digits, _ := money.Digits(currency)
	return money.Format(amount, digits)
}
