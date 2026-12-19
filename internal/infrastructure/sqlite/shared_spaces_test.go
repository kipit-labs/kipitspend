package sqlite

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// A database with groups: each becomes a shared space with the same ids, its people its owners, its entries its own
// with their shares, rules and links; the copies groups wrote to their members' own entries go, and so does the
// "Shared" category they went in once empty.
func TestMigrateToSharedSpaces(t *testing.T) {
	ctx := context.Background()
	path, sqldb := migratedBefore(t, "00013")
	old := &Store{db: bun.NewDB(sqldb, sqlitedialect.New())}
	a, err := old.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "a@b.c", Name: "A", PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := old.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "b@b.c", Name: "B", PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Format(time.RFC3339Nano)
	for _, q := range []string{
		"INSERT INTO categories (id, space_id, kind, name, name_key, icon, colour, position) VALUES ('shared', 'A', 'expense', 'Shared', 'shared', 'x', '#fff', 0)",
		"INSERT INTO categories (id, space_id, kind, name, name_key, icon, colour, position) VALUES ('food', 'A', 'expense', 'Food', 'food', 'x', '#fff', 1)",
		"INSERT INTO pots (id, name, kind, currency, created_at) VALUES ('p', 'Flat', 'flat', 'EUR', '" + at + "')",
		"INSERT INTO pot_members (id, pot_id, user_id, name, weight, category_id, position, created_at) VALUES ('ma', 'p', 'A', 'A', 2, 'shared', 0, '" + at + "')",
		"INSERT INTO pot_members (id, pot_id, user_id, name, weight, position, created_at) VALUES ('mb', 'p', 'B', 'B', 1, 1, '" + at + "')",
		"INSERT INTO pot_members (id, pot_id, name, weight, position, created_at) VALUES ('ms', 'p', 'Sam', 1, 2, '" + at + "')",
		"INSERT INTO pot_categories (id, pot_id, name, icon, colour, position) VALUES ('pfood', 'p', 'Groceries', 'x', '#fff', 0)",
		"INSERT INTO pot_categories (id, pot_id, name, icon, colour, position) VALUES ('pother', 'p', 'Other', 'x', '#fff', 1)",
		"INSERT INTO pot_rules (id, pot_id, name, brackets, position, created_at) VALUES ('r', 'p', 'Half', '[{\"bp\":5000}]', 0, '" + at + "')",
		"INSERT INTO pot_links (id, pot_id, token_hash, created_by, created_at, expires_at) VALUES ('l', 'p', x'01', 'A', '" + at + "', '2999-01-01T00:00:00Z')",
		"INSERT INTO pot_entries (id, pot_id, kind, date, amount, category_id, note, member_id, rule_id, created_by, created_at, updated_at) " +
			"VALUES ('spent', 'p', 'spent', '2027-01-02', 900, 'pfood', ' Market ', 'ma', 'r', 'A', '" + at + "', '" + at + "')",
		"INSERT INTO pot_entries (id, pot_id, kind, date, amount, member_id, created_at, updated_at) VALUES ('nocat', 'p', 'spent', '2027-01-03', 100, 'mb', '" + at + "', '" + at + "')",
		"INSERT INTO pot_entries (id, pot_id, kind, date, amount, member_id, created_at, updated_at) VALUES ('put', 'p', 'put_in', '2027-01-01', 500, 'mb', '" + at + "', '" + at + "')",
		"INSERT INTO pot_entries (id, pot_id, kind, date, amount, member_id, to_member_id, created_at, updated_at) VALUES ('paid', 'p', 'transfer', '2027-01-04', 300, 'mb', 'ma', '" + at + "', '" + at + "')",
		"INSERT INTO pot_shares (pot_entry_id, member_id, amount) VALUES ('spent', 'ma', 450), ('spent', 'ms', 450), ('nocat', 'mb', 100)",
		"INSERT INTO entries (id, space_id, kind, date, amount, currency, home_amount, category_id, created_at, updated_at, pot_entry_id) " +
			"VALUES ('mirror', 'A', 'expense', '2027-01-02', 450, 'EUR', 450, 'shared', '" + at + "', '" + at + "', 'spent')",
		"INSERT INTO entries (id, space_id, kind, date, amount, currency, home_amount, category_id, created_at, updated_at) " +
			"VALUES ('mine', 'A', 'expense', '2027-01-02', 70, 'EUR', 70, 'food', '" + at + "', '" + at + "')",
	} {
		q = strings.NewReplacer("'A'", "'"+a.ID+"'", "'B'", "'"+b.ID+"'").Replace(q)
		if _, err := sqldb.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_ = sqldb.Close()

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if sp, err := s.GetSpace(ctx, b.ID, "p"); err != nil || sp.Kind != "flat" || sp.Name != "Flat" || sp.Role != domain.Owner {
		t.Fatalf("b's flat %+v, %v", sp, err)
	}
	g, err := s.GetGroup(ctx, a.ID, "p")
	if err != nil || len(g.Members) != 3 || g.Members[0].Role != domain.Owner || g.Members[0].Weight != 2 || g.Members[2].Role != "" || !g.Monthly {
		t.Fatalf("the group %+v, %v", g, err)
	}
	cs, err := s.GroupCategories(ctx, a.ID, "p")
	if err != nil || len(cs) != 2 || cs[0].ID != "pfood" || !cs[1].Other {
		t.Fatalf("its categories %+v, %v", cs, err)
	}
	es, err := s.ListGroupEntries(ctx, a.ID, "p")
	if err != nil || len(es) != 4 {
		t.Fatalf("its entries %+v, %v", es, err)
	}
	byID := map[string]domain.GroupEntry{}
	for _, e := range es {
		byID[e.ID] = e
	}
	if e := byID["spent"]; e.Kind != domain.Spent || e.CategoryID != "pfood" || e.RuleID != "r" || len(e.Shares) != 2 || e.Shares[1].Amount != 450 {
		t.Fatalf("spent %+v", e)
	}
	if e := byID["nocat"]; e.CategoryID != "pother" {
		t.Fatalf("spent without a category %+v", e)
	}
	if e := byID["paid"]; e.Kind != domain.Transfer || e.ToMemberID != "ma" || e.CategoryID != "" {
		t.Fatalf("transfer %+v", e)
	}
	if rs, _ := s.Rules(ctx, a.ID, "p"); len(rs) != 1 || rs[0].Brackets[0].BP != 5000 {
		t.Fatalf("its rules %+v", rs)
	}
	if ls, _ := s.Links(ctx, a.ID, "p", time.Now()); len(ls) != 1 {
		t.Fatalf("its links %+v", ls)
	}
	if mine, _ := s.ListEntries(ctx, a.ID, domain.EntryFilter{}, 10); len(mine) != 1 || mine[0].ID != "mine" {
		t.Fatalf("a's own entries %+v", mine)
	}
	if own, _ := s.ListCategories(ctx, a.ID); len(own) != 1 || own[0].ID != "food" {
		t.Fatalf("a's categories %+v", own)
	}
	var bad int
	if err := s.db.NewRaw("SELECT count(*) FROM pragma_foreign_key_check").Scan(ctx, &bad); err != nil || bad != 0 {
		t.Fatalf("foreign keys broken: %d, %v", bad, err)
	}
	// Both people gone, the space goes with its money.
	for _, u := range []string{a.ID, b.ID} {
		if err := s.DeleteUser(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	var left int
	if err := s.db.NewRaw("SELECT (SELECT count(*) FROM spaces) + (SELECT count(*) FROM entries) + (SELECT count(*) FROM entry_shares)").
		Scan(ctx, &left); err != nil || left != 0 {
		t.Fatalf("left: %d, %v", left, err)
	}
}
