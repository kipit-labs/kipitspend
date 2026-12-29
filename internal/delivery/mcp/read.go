package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/groups"
)

func (t *tools) addReads(srv *mcp.Server) {
	no := false
	reads := func(name, title, description string) *mcp.Tool {
		return &mcp.Tool{Name: name, Title: title, Description: description,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &no}}
	}
	add(t, srv, reads("list_spaces", "List spaces", "The person's spaces, the personal one first."), t.listSpaces)
	add(t, srv, reads("get_space", "Read a space",
		"A space's categories and the person's payment methods, with their ids; a shared space's members and sharing rules too."), t.getSpace)
	add(t, srv, reads("month_overview", "Month overview",
		"A month of a space: income and spending for it and the five months before, its spending by category, and the monthly budgets."), t.overview)
	add(t, srv, reads("year_overview", "Year overview",
		"A year of a space against the year before: income and spending by month and by category. "+
			"While the year runs, the year before counts to the same day only, comparedTo."), t.year)
	add(t, srv, reads("search_entries", "Search entries",
		"Expenses and incomes of a space, newest first, at most 100 a page, with the totals of all that match."), t.search)
	add(t, srv, reads("get_balances", "Shared space balances",
		"Who put in what in a shared space, where each member stands, and the payments that would settle it."), t.balances)
	add(t, srv, reads("list_recurring", "List recurring entries",
		"A space's templates, which make an entry on their own every so many days, weeks or months. "+
			"Look here before adding a charge that repeats: one its template makes too would count twice."), t.listRecurring)
}

type spaceIn struct {
	Space string `json:"space,omitempty" jsonschema:"the space's id from list_spaces; the personal space when left out"`
}

type space struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Kind     domain.SpaceKind `json:"kind" jsonschema:"personal, or a shared space's kind"`
	Currency string           `json:"currency" jsonschema:"what the space's totals are in"`
	Role     domain.Role      `json:"role" jsonschema:"the person's: owner and editor may add entries, viewer only reads"`
}

func spaceOf(s domain.Space) space {
	return space{ID: s.ID, Name: s.Name, Kind: s.Kind, Currency: s.Currency, Role: s.Role}
}

type spacesOut struct {
	Spaces []space `json:"spaces"`
}

func (t *tools) listSpaces(ctx context.Context, me domain.User, _ struct{}) (spacesOut, error) {
	list, err := t.Spaces.List(ctx, me)
	out := spacesOut{Spaces: make([]space, len(list))}
	for i, s := range list {
		out.Spaces[i] = spaceOf(s)
	}
	return out, err
}

type named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type category struct {
	named
	Kind domain.Kind `json:"kind"`
}

type member struct {
	named
	You    bool  `json:"you,omitempty" jsonschema:"the person the agent acts for"`
	Weight int64 `json:"weight" jsonschema:"their part, among the members' weights"`
}

type rule struct {
	named
	Default bool `json:"default,omitempty" jsonschema:"the rule the app preselects"`
}

type spaceOut struct {
	space
	Categories     []category `json:"categories"`
	PaymentMethods []named    `json:"paymentMethods"`
	Members        []member   `json:"members,omitempty"`
	Rules          []rule     `json:"rules,omitempty" jsonschema:"ways to share an expense a member paid, instead of the weights"`
}

func (t *tools) getSpace(ctx context.Context, me domain.User, in spaceIn) (spaceOut, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return spaceOut{}, err
	}
	out := spaceOut{space: spaceOf(ac.Space), Categories: []category{}, PaymentMethods: []named{}}
	cs, err := t.Categories.List(ctx, ac)
	if err != nil {
		return spaceOut{}, err
	}
	for _, c := range cs {
		if !c.Archived {
			out.Categories = append(out.Categories, category{named{c.ID, c.Name}, c.Kind})
		}
	}
	ms, err := t.Methods.List(ctx, me.ID)
	if err != nil {
		return spaceOut{}, err
	}
	for _, m := range ms {
		if !m.Archived {
			out.PaymentMethods = append(out.PaymentMethods, named{m.ID, m.Name})
		}
	}
	if ac.Space.Kind == domain.Personal {
		return out, nil
	}
	g, err := t.Groups.Get(ctx, ac)
	if err != nil {
		return spaceOut{}, err
	}
	for _, m := range g.Members {
		out.Members = append(out.Members, member{named{m.ID, m.Name}, m.UserID == me.ID, m.Weight})
	}
	rs, err := t.Groups.Rules(ctx, ac)
	if err != nil {
		return spaceOut{}, err
	}
	for _, r := range rs {
		out.Rules = append(out.Rules, rule{named{r.ID, r.Name}, r.Default})
	}
	return out, nil
}

type monthIn struct {
	spaceIn
	Month string `json:"month,omitempty" jsonschema:"YYYY-MM"`
}

type monthTotals struct {
	Month   string `json:"month"`
	Income  string `json:"income"`
	Expense string `json:"expense"`
}

type spending struct {
	CategoryID string `json:"categoryId,omitempty" jsonschema:"left out for the budget on all spending"`
	Category   string `json:"category,omitempty"`
	Amount     string `json:"amount"`
}

type overviewOut struct {
	Month      string        `json:"month"`
	Currency   string        `json:"currency" jsonschema:"of every amount here"`
	Months     []monthTotals `json:"months" jsonschema:"oldest first, the month itself last"`
	ByCategory []spending    `json:"byCategory" jsonschema:"what the month spent, the largest first"`
	Budgets    []spending    `json:"budgets" jsonschema:"the monthly limits"`
}

func (t *tools) overview(ctx context.Context, me domain.User, in monthIn) (overviewOut, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return overviewOut{}, err
	}
	o, err := t.Entries.Overview(ctx, ac, in.Month)
	if err != nil {
		return overviewOut{}, err
	}
	names, err := t.categoryNames(ctx, ac)
	if err != nil {
		return overviewOut{}, err
	}
	cur := o.Currency
	out := overviewOut{Month: o.Month, Currency: cur, Months: []monthTotals{}, ByCategory: []spending{}, Budgets: []spending{}}
	for _, m := range o.Months {
		out.Months = append(out.Months, monthTotals{m.Month, format(m.Income, cur), format(m.Expense, cur)})
	}
	for _, c := range o.ByCategory {
		out.ByCategory = append(out.ByCategory, spending{c.CategoryID, names[c.CategoryID], format(c.Amount, cur)})
	}
	for _, b := range o.Budgets {
		out.Budgets = append(out.Budgets, spending{b.CategoryID, names[b.CategoryID], format(b.MonthLimit, cur)})
	}
	return out, nil
}

type yearIn struct {
	spaceIn
	Year string `json:"year,omitempty" jsonschema:"YYYY; this year when left out"`
}

type yearTotals struct {
	Income        string `json:"income"`
	Expense       string `json:"expense"`
	BeforeIncome  string `json:"beforeIncome" jsonschema:"the year before's"`
	BeforeExpense string `json:"beforeExpense"`
}

type yearMonth struct {
	Month string `json:"month"`
	yearTotals
}

type yearCategory struct {
	CategoryID string      `json:"categoryId"`
	Category   string      `json:"category"`
	Kind       domain.Kind `json:"kind"`
	Amount     string      `json:"amount"`
	Before     string      `json:"before" jsonschema:"the year before's"`
}

type yearOut struct {
	Year       string         `json:"year"`
	Currency   string         `json:"currency" jsonschema:"of every amount here"`
	ComparedTo string         `json:"comparedTo" jsonschema:"the last day counted of the year before"`
	Total      yearTotals     `json:"total"`
	Months     []yearMonth    `json:"months"`
	ByCategory []yearCategory `json:"byCategory" jsonschema:"the largest first"`
}

func (t *tools) year(ctx context.Context, me domain.User, in yearIn) (yearOut, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return yearOut{}, err
	}
	y, err := t.Entries.Year(ctx, ac, in.Year)
	if err != nil {
		return yearOut{}, err
	}
	names, err := t.categoryNames(ctx, ac)
	if err != nil {
		return yearOut{}, err
	}
	totals := func(now, before domain.Totals) yearTotals {
		return yearTotals{format(now.Income, y.Currency), format(now.Expense, y.Currency), format(before.Income, y.Currency),
			format(before.Expense, y.Currency)}
	}
	out := yearOut{Year: y.Year, Currency: y.Currency, ComparedTo: y.ComparedTo, Total: totals(y.Total, y.Before), ByCategory: []yearCategory{}}
	for _, m := range y.Months {
		out.Months = append(out.Months, yearMonth{m.Month, totals(m.Totals, m.Before)})
	}
	for _, c := range y.ByCategory {
		out.ByCategory = append(out.ByCategory, yearCategory{c.CategoryID, names[c.CategoryID], c.Kind,
			format(c.Amount, y.Currency), format(c.Before, y.Currency)})
	}
	return out, nil
}

// categoryNames are the space's by id, archived ones too.
func (t *tools) categoryNames(ctx context.Context, ac domain.Access) (map[string]string, error) {
	cs, err := t.Categories.List(ctx, ac)
	names := make(map[string]string, len(cs))
	for _, c := range cs {
		names[c.ID] = c.Name
	}
	return names, err
}

type searchIn struct {
	monthIn
	Kind       domain.Kind `json:"kind,omitempty" jsonschema:"expense or income; both when left out"`
	CategoryID string      `json:"categoryId,omitempty"`
	Query      string      `json:"query,omitempty" jsonschema:"text to find in the notes"`
	After      string      `json:"after,omitempty" jsonschema:"the next of the page before, for the page after it"`
}

type entry struct {
	ID         string      `json:"id"`
	Kind       domain.Kind `json:"kind"`
	Date       string      `json:"date"`
	Amount     string      `json:"amount"`
	Currency   string      `json:"currency"`
	HomeAmount string      `json:"homeAmount" jsonschema:"the amount in the space's currency"`
	CategoryID string      `json:"categoryId"`
	Category   string      `json:"category"`
	Note       string      `json:"note"`
	MethodID   string      `json:"methodId,omitempty"`
	MemberID   string      `json:"memberId,omitempty" jsonschema:"in a shared space, who paid; left out for the common pot"`
}

type searchOut struct {
	Entries []entry `json:"entries"`
	Income  string  `json:"income" jsonschema:"of every entry that matches, in the space's currency"`
	Expense string  `json:"expense" jsonschema:"of every entry that matches, in the space's currency"`
	Next    string  `json:"next,omitempty" jsonschema:"there are more: pass it as after"`
}

func (t *tools) search(ctx context.Context, me domain.User, in searchIn) (searchOut, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return searchOut{}, err
	}
	p, err := t.Entries.List(ctx, ac, domain.EntryFilter{Month: in.Month, CategoryID: in.CategoryID, Kind: in.Kind, Query: in.Query}, in.After)
	if err != nil {
		return searchOut{}, err
	}
	names, err := t.categoryNames(ctx, ac)
	if err != nil {
		return searchOut{}, err
	}
	out := searchOut{Entries: make([]entry, len(p.Entries)), Income: format(p.Totals.Income, ac.Space.Currency),
		Expense: format(p.Totals.Expense, ac.Space.Currency), Next: p.Next}
	for i, e := range p.Entries {
		out.Entries[i] = entryOf(e, ac.Space.Currency, names[e.CategoryID])
	}
	return out, nil
}

func entryOf(e domain.Entry, home, category string) entry {
	return entry{ID: e.ID, Kind: e.Kind, Date: e.Date, Amount: format(e.Amount, e.Currency), Currency: e.Currency,
		HomeAmount: format(e.HomeAmount, home), CategoryID: e.CategoryID, Category: category, Note: e.Note, MethodID: e.MethodID, MemberID: e.MemberID}
}

type balancesIn struct {
	Space string `json:"space" jsonschema:"a shared space's id from list_spaces"`
	Month string `json:"month,omitempty" jsonschema:"YYYY-MM; since the space began when left out"`
}

type balance struct {
	MemberID string `json:"memberId"`
	Member   string `json:"member"`
	PutIn    string `json:"putIn" jsonschema:"what they put in or paid for the space"`
	Part     string `json:"part" jsonschema:"their part of what was spent"`
	Balance  string `json:"balance" jsonschema:"above zero they are owed, below they owe; with a month, as it ends"`
}

type payment struct {
	From   string `json:"from" jsonschema:"a member's name, or the pot"`
	To     string `json:"to" jsonschema:"a member's name, or the pot"`
	Amount string `json:"amount"`
}

type balancesOut struct {
	Currency string    `json:"currency" jsonschema:"of every amount here"`
	Spent    string    `json:"spent"`
	Left     string    `json:"left" jsonschema:"in the common pot"`
	Balances []balance `json:"balances"`
	Settle   []payment `json:"settle" jsonschema:"the payments that bring everyone to zero"`
}

func (t *tools) balances(ctx context.Context, me domain.User, in balancesIn) (balancesOut, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return balancesOut{}, err
	}
	g, err := t.Groups.Get(ctx, ac)
	if err != nil {
		return balancesOut{}, err
	}
	es, err := t.Groups.Entries(ctx, ac, in.Month)
	if err != nil {
		return balancesOut{}, err
	}
	return balancesOf(g, es.Summary), nil
}

func balancesOf(g domain.Group, s groups.Summary) balancesOut {
	names := map[string]string{"": "the pot"}
	for _, m := range g.Members {
		names[m.ID] = m.Name
	}
	cur := g.Currency
	out := balancesOut{Currency: cur, Spent: format(s.Spent, cur), Left: format(s.Left, cur), Balances: []balance{}, Settle: []payment{}}
	for _, b := range s.Balances {
		out.Balances = append(out.Balances, balance{b.MemberID, names[b.MemberID], format(b.PutIn, cur), format(b.Part, cur), format(b.Balance, cur)})
	}
	for _, p := range s.Close {
		out.Settle = append(out.Settle, payment{names[p.From], names[p.To], format(p.Amount, cur)})
	}
	return out
}
