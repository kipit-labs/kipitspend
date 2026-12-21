package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/config"
)

// agentsAtHome are the agents of Ana, who owns a flat, and of Bo, who only views it; both let theirs write.
type agentsAtHome struct {
	ana, bo    mcpClient
	mine, flat toolSpace
}

func newAgentsAtHome(t *testing.T) agentsAtHome {
	t.Helper()
	first := newTestApp(t)
	adm := first.setUp(t)
	ana, bo := first.join(t, adm, "ana@kipitspend.test", "Ana"), first.join(t, adm, "bo@kipitspend.test", "Bo")
	var flat struct{ ID string }
	want(t, "a shared space", ana.do("POST", "/api/spaces", map[string]any{"name": "Flat", "kind": "flat", "currency": "EUR",
		"members": []map[string]any{{"userId": userID(t, bo), "role": "viewer"}}}, &flat), http.StatusCreated)
	app := first.atLocalhost(t, func(*config.Config) {})
	agent := agentHost(t)
	h := agentsAtHome{ana: app.agent(t, connectAgent(t, ana.at(app), agent, "read", "write").Access),
		bo: app.agent(t, connectAgent(t, bo.at(app), agent, "read", "write").Access)}
	h.ana.call("get_space", nil, &h.mine)
	h.ana.call("get_space", map[string]any{"space": flat.ID}, &h.flat)
	return h
}

// Ana's agent pauses templates of hers and of the flat, and resumes one; Bo's can't.
func TestJourneyAgentPausesRecurring(t *testing.T) {
	h := newAgentsAtHome(t)
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }
	gym := map[string]any{"kind": "expense", "date": day(3), "amount": "29.90", "categoryId": byName(t, h.mine.Categories, "expense", "Leisure"),
		"every": 4, "unit": "week"}
	var r toolRecurring
	h.ana.call("add_recurring", gym, &r)
	h.ana.call("pause_recurring", map[string]any{"id": r.ID, "paused": true}, &r)
	if !r.Paused || r.Category != "Leisure" || r.Amount != "29.90" {
		t.Fatalf("paused %+v", r)
	}
	h.ana.call("pause_recurring", map[string]any{"id": r.ID, "paused": false}, &r)
	if r.Paused || r.NextDate != day(3) {
		t.Fatalf("resumed %+v", r)
	}

	var power toolRecurring
	h.ana.call("add_recurring", map[string]any{"space": h.flat.ID, "kind": "expense", "date": day(3), "amount": "60", "every": 1, "unit": "month",
		"categoryId": byName(t, h.flat.Categories, "expense", "Food"), "memberId": h.flat.Members[0].ID}, &power)
	inFlat := map[string]any{"space": h.flat.ID, "id": power.ID, "paused": true}
	h.bo.refused("pause_recurring", inFlat, "your role in this space")
	h.bo.refused("pause_recurring", map[string]any{"space": h.mine.ID, "id": r.ID, "paused": true}, "no such space")
	h.bo.refused("pause_recurring", map[string]any{"id": r.ID, "paused": true}, "no such recurring entry")
	h.ana.call("pause_recurring", inFlat, &power)
	if !power.Paused {
		t.Fatalf("the flat's %+v", power)
	}
}
