package main

import (
	"database/sql"
	"net/http"
	"strings"
	"testing"
)

// Ana shares her family group with a link: her family, signed out, reads it, without anyone's account id, until she
// revokes it. Bo, no member, gets 404 on every link route; a made-up token is 404 too.
func TestJourneyShareLinks(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")
	family := app.client(t)

	var g groupJSON
	want(t, "create", ana.do("POST", "/api/spaces", map[string]any{"name": "Family", "kind": "other", "currency": "EUR",
		"members": []map[string]any{{"name": "Mum"}}}, &g), http.StatusCreated)
	base := "/api/spaces/" + g.ID
	ana.do("POST", base+"/ledger", map[string]any{"kind": "put_in", "date": "2027-01-15", "amount": 4000, "memberId": g.Members[0].ID}, nil)

	want(t, "too long", ana.do("POST", base+"/links", map[string]int{"days": 366}, nil), http.StatusBadRequest, "invalid_link")
	var l struct{ ID, Token, ExpiresAt, CreatedBy string }
	want(t, "share", ana.do("POST", base+"/links", map[string]int{"days": 7}, &l), http.StatusCreated)
	if len(l.Token) < 43 || l.ExpiresAt == "" {
		t.Fatalf("link %+v", l)
	}
	var ls []struct{ ID, Token string }
	want(t, "links", ana.do("GET", base+"/links", nil, &ls), http.StatusOK)
	if len(ls) != 1 || ls[0].ID != l.ID || ls[0].Token != "" {
		t.Fatalf("links %+v", ls)
	}

	var v struct {
		Group struct {
			Name    string
			Members []map[string]any
		}
		Entries []map[string]any
		Summary struct{ In int64 }
	}
	r := family.do("GET", "/api/shared/"+l.Token, nil, &v)
	want(t, "the family reads", r, http.StatusOK)
	if v.Group.Name != "Family" || len(v.Entries) != 1 || v.Summary.In != 4000 {
		t.Fatalf("shared %+v", v)
	}
	if strings.Contains(r.String(), `"userId"`) || strings.Contains(r.String(), `"createdBy"`) {
		t.Fatalf("an account id shows: %s", r)
	}
	if r.header.Get("Referrer-Policy") != "no-referrer" || r.header.Get("X-Robots-Tag") != "noindex" || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("headers %v", r.header)
	}
	want(t, "made up", family.do("GET", "/api/shared/"+strings.Repeat("A", 52), nil, nil), http.StatusNotFound, "not_found")

	// Bo is no member: every link route is 404.
	for _, c := range [][3]string{{"GET", base + "/links", ""}, {"POST", base + "/links", `{"days":7}`}, {"DELETE", base + "/links/" + l.ID, ""}} {
		var body any
		if c[2] != "" {
			body = c[2]
		}
		want(t, "bo "+c[0]+" "+c[1], bo.do(c[0], c[1], body, nil), http.StatusNotFound, "not_found")
	}

	want(t, "revoke", ana.do("DELETE", base+"/links/"+l.ID, nil, nil), http.StatusNoContent)
	want(t, "revoked", family.do("GET", "/api/shared/"+l.Token, nil, nil), http.StatusNotFound, "not_found")

	// A link whose time ran out reads nothing either, and is no longer listed.
	want(t, "share again", ana.do("POST", base+"/links", map[string]int{"days": 1}, &l), http.StatusCreated)
	want(t, "the family reads again", family.do("GET", "/api/shared/"+l.Token, nil, nil), http.StatusOK)
	db, err := sql.Open("sqlite", app.path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec("UPDATE space_links SET expires_at = '2000-01-01 00:00:00+00:00' WHERE id = ?", l.ID); err != nil {
		t.Fatal(err)
	}
	want(t, "expired", family.do("GET", "/api/shared/"+l.Token, nil, nil), http.StatusNotFound, "not_found")
	want(t, "links", ana.do("GET", base+"/links", nil, &ls), http.StatusOK)
	if len(ls) != 0 {
		t.Fatalf("expired listed %+v", ls)
	}
}
