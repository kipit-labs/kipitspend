package mcp

import (
	"cmp"
	"context"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
	"github.com/kipit-labs/kipitspend/internal/usecase/groups"
)

const noEntry = "no such entry in this space: search_entries has the ids"

type updateIn struct {
	ID         string      `json:"id" jsonschema:"one of search_entries'"`
	Kind       domain.Kind `json:"kind,omitempty" jsonschema:"expense or income; another one needs a category of it"`
	Date       string      `json:"date,omitempty" jsonschema:"YYYY-MM-DD"`
	Amount     string      `json:"amount,omitempty" jsonschema:"a decimal above zero, such as 12.30"`
	Currency   string      `json:"currency,omitempty" jsonschema:"ISO 4217; the amount stays the same figure, in it"`
	Rate       string      `json:"rate,omitempty" jsonschema:"for another currency than the space's: how much one unit of it is worth in the space's currency; left out, its date's, when the server knows it"`
	CategoryID string      `json:"categoryId,omitempty" jsonschema:"one of get_space's, of the same kind"`
	MethodID   *string     `json:"methodId,omitempty" jsonschema:"the payment method, one of get_space's; empty for none"`
	Note       *string     `json:"note,omitempty" jsonschema:"200 characters at most; empty for none"`
}

type entryChange struct {
	Was entry `json:"was"`
	Now entry `json:"now"`
}

// or is what v points at, old for nil.
func or(v *string, old string) string {
	if v == nil {
		return old
	}
	return *v
}

func (t *tools) updateEntry(ctx context.Context, me domain.User, in updateIn) (entryChange, error) {
	ac, err := t.access(ctx, me, "")
	if err != nil {
		return entryChange{}, err
	}
	old, err := t.Entries.Get(ctx, ac, in.ID)
	if err != nil {
		return entryChange{}, missing(err, noEntry)
	}
	names, err := t.categoryNames(ctx, ac)
	if err != nil {
		return entryChange{}, err
	}
	currency, rate := cmp.Or(in.Currency, old.Currency), in.Rate
	if rate == "" && currency == old.Currency {
		rate = old.Rate
	}
	amount, err := parse(cmp.Or(in.Amount, format(old.Amount, old.Currency)), currency)
	if err != nil {
		return entryChange{}, err
	}
	e, err := t.Entries.Put(ctx, ac, old.ID, entries.Input{Kind: cmp.Or(in.Kind, old.Kind), Date: cmp.Or(in.Date, old.Date), Amount: amount,
		Currency: currency, Rate: rate, CategoryID: cmp.Or(in.CategoryID, old.CategoryID), MethodID: or(in.MethodID, old.MethodID), Note: or(in.Note, old.Note)})
	if err != nil {
		return entryChange{}, err
	}
	home := ac.Space.Currency
	return entryChange{Was: entryOf(old, home, names[old.CategoryID]), Now: entryOf(e, home, names[e.CategoryID])}, nil
}

type updateSharedIn struct {
	Space      string   `json:"space" jsonschema:"the shared space's id from list_spaces"`
	ID         string   `json:"id" jsonschema:"an entry of the space: search_entries has its expenses' ids"`
	Date       string   `json:"date,omitempty" jsonschema:"YYYY-MM-DD"`
	Amount     string   `json:"amount,omitempty" jsonschema:"a decimal above zero, in the space's currency"`
	MemberID   *string  `json:"memberId,omitempty" jsonschema:"the member who paid or put in, one of get_space's; empty when the common pot paid"`
	ToMemberID string   `json:"toMemberId,omitempty" jsonschema:"for a transfer, the member who receives it"`
	CategoryID string   `json:"categoryId,omitempty" jsonschema:"for spent, an expense category of get_space's"`
	For        []string `json:"for,omitempty" jsonschema:"for spent, the ids of the members it is for; an empty list for all of them; give it along with ruleId"`
	RuleID     *string  `json:"ruleId,omitempty" jsonschema:"for spent paid by a member, one of get_space's rules to share it by; empty for the weights"`
	Note       *string  `json:"note,omitempty" jsonschema:"200 characters at most; empty for none"`
}

type sharedChange struct {
	Was sharedEntry `json:"was"`
	Now sharedEntry `json:"now"`
}

func (t *tools) updateShared(ctx context.Context, me domain.User, in updateSharedIn) (sharedChange, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return sharedChange{}, err
	}
	old, err := t.Groups.Entry(ctx, ac, in.ID)
	if err != nil {
		return sharedChange{}, missing(err, noEntry)
	}
	cur := ac.Space.Currency
	amount := old.Amount
	if in.Amount != "" {
		if amount, err = parse(in.Amount, cur); err != nil {
			return sharedChange{}, err
		}
	}
	if in.For == nil { // it stays for those who share it
		for _, s := range old.Shares {
			in.For = append(in.For, s.MemberID)
		}
	}
	e, err := t.Groups.PutEntry(ctx, ac, old.ID, groups.EntryInput{Kind: old.Kind, Date: cmp.Or(in.Date, old.Date), Amount: amount,
		CategoryID: cmp.Or(in.CategoryID, old.CategoryID), Note: or(in.Note, old.Note), MemberID: or(in.MemberID, old.MemberID),
		ToMemberID: cmp.Or(in.ToMemberID, old.ToMemberID), For: in.For, RuleID: or(in.RuleID, old.RuleID)})
	if err != nil {
		return sharedChange{}, err
	}
	return sharedChange{Was: sharedOf(old, cur), Now: sharedOf(e, cur)}, nil
}
