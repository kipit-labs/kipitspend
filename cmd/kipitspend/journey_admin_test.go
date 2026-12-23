package main

import (
	"net/http"
	"testing"

	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitspend/internal/config"
)

// The admin makes Bo admin: he then sees the members and invites people himself.
func TestJourneyMakeAdmin(t *testing.T) {
	app := newTestApp(t)
	admin := app.setUp(t)
	bo := app.join(t, admin, "bo@kipitspend.test", "Bo")
	want(t, "Bo can't invite yet", bo.do("POST", "/api/admin/invites", map[string]string{"email": "cy@kipitspend.test"}, nil), http.StatusForbidden, "admin_only")

	var members []user
	want(t, "members", admin.do("GET", "/api/admin/users", nil, &members), http.StatusOK)
	if len(members) != 2 || members[1].Name != "Bo" || members[1].admin() {
		t.Fatalf("members = %+v", members)
	}
	want(t, "make Bo admin", admin.do("PUT", "/api/admin/users/"+members[1].ID+"/groups/admin", nil, nil), http.StatusNoContent)
	var me user
	bo.do("GET", "/api/me", nil, &me)
	if !me.admin() {
		t.Fatal("Bo isn't admin")
	}
	// An admin's session needs a second factor first.
	want(t, "Bo invites without one", bo.do("POST", "/api/admin/invites", map[string]string{"email": "cy@kipitspend.test"}, nil),
		http.StatusForbidden, "mfa_setup_required")
	secondFactor(t, bo)
	app.join(t, bo, "cy@kipitspend.test", "Cy")
	want(t, "Bo sees three", bo.do("GET", "/api/admin/users", nil, &members), http.StatusOK)
	if len(members) != 3 {
		t.Errorf("members = %+v", members)
	}
}

// With KIPITSPEND_ADMIN_MFA=false an admin goes on without a second factor; once they add one it is asked for.
func TestJourneyAdminMFAOptional(t *testing.T) {
	app := newTestAppWith(t, func(c *config.Config) { c.AdminMFAOptional = true })
	admin := app.client(t)
	want(t, "setup", admin.do("POST", "/api/auth/setup",
		map[string]string{"setupToken": setupToken, "email": "admin@kipitspend.test", "name": "Admin", "password": password}, nil), http.StatusCreated)
	want(t, "no second factor", admin.do("GET", "/api/admin/users", nil, nil), http.StatusOK)
	bo := app.join(t, admin, "bo@kipitspend.test", "Bo")
	want(t, "a member", bo.do("GET", "/api/admin/audit", nil, nil), http.StatusForbidden, "admin_only")
	recovery := secondFactor(t, admin)
	want(t, "just passed it", admin.do("GET", "/api/admin/audit", nil, nil), http.StatusOK)

	again := app.client(t)
	want(t, "password alone", again.do("POST", "/api/auth/login", map[string]string{"email": "admin@kipitspend.test", "password": password}, nil), http.StatusAccepted)
	want(t, "not signed in yet", again.do("GET", "/api/admin/users", nil, nil), http.StatusUnauthorized)
	want(t, "the second factor", again.do("POST", "/api/auth/mfa", map[string]string{"code": recovery}, nil), http.StatusOK)
	want(t, "then admin", again.do("GET", "/api/admin/users", nil, nil), http.StatusOK)
}

// An admin of kipitid's whose sign-in there passed no second factor is one here with KIPITSPEND_ADMIN_MFA=false only;
// a member stays one either way.
func TestJourneyKipitidAdminMFA(t *testing.T) {
	for _, optional := range []bool{false, true} {
		k := clienttest.NewKipitid(t, "kipitspend", oidcSecret)
		oidc := withOIDC(k.Provider, true)
		w := connectTo(t, k, newTestAppWith(t, func(c *config.Config) { oidc(c); c.AdminMFAOptional = optional }))
		ana := w.signInFrom(&clienttest.User{Subject: "sub-ana", Groups: []string{"kipitspend:admin"}, AMR: []string{"pwd"}})
		if r := ana.do("GET", "/api/admin/users", nil, nil); optional {
			want(t, "optional", r, http.StatusOK)
		} else {
			want(t, "required", r, http.StatusForbidden, "provider_mfa_required")
		}
		want(t, "a member", w.signIn("sub-bo", "Bo").do("GET", "/api/admin/users", nil, nil), http.StatusForbidden, "admin_only")
	}
}

// Bo leaves: his account goes, and his email can be invited again. The admin can't leave the others without an admin; once Ana is one, the admin can go.
func TestJourneyDeleteAccount(t *testing.T) {
	app := newTestApp(t)
	admin := app.setUp(t)
	ana := app.join(t, admin, "ana@kipitspend.test", "Ana")
	bo := app.join(t, admin, "bo@kipitspend.test", "Bo")
	var anaMe, boMe user
	ana.do("GET", "/api/me", nil, &anaMe)
	bo.do("GET", "/api/me", nil, &boMe)
	want(t, "wrong password", bo.do("DELETE", "/api/me", map[string]string{"password": "not my password"}, nil), http.StatusBadRequest, "wrong_password")
	want(t, "Bo deletes his account", bo.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
	want(t, "signed out", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	want(t, "can't sign back in", bo.do("POST", "/api/auth/login", map[string]string{"email": "bo@kipitspend.test", "password": password}, nil),
		http.StatusUnauthorized)
	var members []user
	want(t, "members", admin.do("GET", "/api/admin/users", nil, &members), http.StatusOK)
	for _, m := range members {
		if m.ID == boMe.ID {
			t.Errorf("Bo is still a member: %+v", m)
		}
	}
	app.join(t, admin, "bo@kipitspend.test", "Bo again")

	want(t, "the only admin", admin.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusConflict, "last_admin")
	want(t, "make Ana admin", admin.do("PUT", "/api/admin/users/"+anaMe.ID+"/groups/admin", nil, nil), http.StatusNoContent)
	want(t, "then the admin can go", admin.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
}

// The admin signs Bo out of his devices, which doesn't keep him out, then deletes his account; not their own, from the
// members page.
func TestJourneyAdminEndsSessionsAndDeletes(t *testing.T) {
	app := newTestApp(t)
	admin := app.setUp(t)
	bo := app.join(t, admin, "bo@kipitspend.test", "Bo")
	var me, adminMe user
	bo.do("GET", "/api/me", nil, &me)
	admin.do("GET", "/api/me", nil, &adminMe)

	var sessions []struct{ ID string }
	want(t, "Bo's devices", admin.do("GET", "/api/admin/users/"+me.ID+"/sessions", nil, &sessions), http.StatusOK)
	if len(sessions) != 1 {
		t.Fatalf("sessions = %+v", sessions)
	}
	want(t, "sign Bo out everywhere", admin.do("DELETE", "/api/admin/users/"+me.ID+"/sessions", nil, nil), http.StatusNoContent)
	want(t, "Bo signed out", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	want(t, "Bo signs in again", bo.do("POST", "/api/auth/login", map[string]string{"email": "bo@kipitspend.test", "password": password}, nil),
		http.StatusOK)

	want(t, "the admin's own account", admin.do("DELETE", "/api/admin/users/"+adminMe.ID, nil, nil), http.StatusBadRequest, "self")
	want(t, "delete Bo", admin.do("DELETE", "/api/admin/users/"+me.ID, nil, nil), http.StatusNoContent)
	want(t, "Bo gone", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	var members []user
	want(t, "members", admin.do("GET", "/api/admin/users", nil, &members), http.StatusOK)
	if len(members) != 1 {
		t.Errorf("members = %+v", members)
	}
}
