package httpapi_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"sync"
	"testing"

	httpapi "pimed/internal/adapters/inbound/http"
)

func TestSetupCode(t *testing.T) {
	t.Run("wrong codes are rejected and rate limited", func(t *testing.T) {
		h := newHandler(t)
		c := &client{t: t, h: h}
		for _, body := range []string{
			`{"username":"admin","password":"password1"}`,
			`{"setupCode":"","username":"admin","password":"password1"}`,
			`{"setupCode":"ABCD-EFGH-JKMP","username":"admin","password":"password1"}`,
			`{"setupCode":"nope","username":"x","password":"short"}`, // code is checked before validation
		} {
			if res := c.expect("POST", "/api/setup", body, 403); res.body["error"] != "invalid setup code" {
				t.Fatalf("%s: body %s", body, res.raw)
			}
		}
		for range httpapi.DefaultLoginMaxFailures - 4 {
			c.expect("POST", "/api/setup", `{"setupCode":"wrong","username":"admin","password":"password1"}`, 403)
		}
		// Even the right code is refused once the IP is exhausted...
		if res := c.expect("POST", "/api/setup", setupJSON("admin", "password1"), 429); res.header.Get("Retry-After") == "" {
			t.Fatal("missing Retry-After")
		}
		// ...but other clients are not; case, spaces and dashes are ignored.
		other := &client{t: t, h: h, addr: "192.0.2.2:1234"}
		other.expect("POST", "/api/setup", `{"setupCode":" abcd efgh-jkmn ","username":"admin","password":"password1"}`, 201)
	})

	t.Run("success deletes the code and closes setup", func(t *testing.T) {
		h, codeFile := newHandlerWithCodeFile(t, httpapi.Options{})
		admin := &client{t: t, h: h}
		admin.expect("POST", "/api/setup", setupJSON("admin", "password1"), 201)
		if _, err := os.Stat(codeFile); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("setup code file not deleted: %v", err)
		}

		// Closed setup answers 409 with or without a code, even to a rate-limited client.
		other := &client{t: t, h: h, addr: "192.0.2.3:1234"}
		other.expect("POST", "/api/setup", `{"username":"evil","password":"password1"}`, 409)
		other.expect("POST", "/api/setup", setupJSON("evil", "password1"), 409)
		for i := range httpapi.DefaultLoginMaxFailures {
			other.expect("POST", "/api/auth/login", `{"username":"ghost`+string(rune('a'+i))+`","password":"wrongpass"}`, 401)
		}
		other.expect("POST", "/api/auth/login", `{"username":"admin","password":"password1"}`, 429)
		if res := other.expect("POST", "/api/setup", `{}`, 409); res.body["error"] != "setup already completed" {
			t.Fatalf("409 body %s", res.raw)
		}
	})
}

// newAdminAndBob sets up admin (id 1) and creates bob (id 2, password2).
func newAdminAndBob(t *testing.T) (*client, func() *client) {
	t.Helper()
	h := newHandler(t)
	admin := &client{t: t, h: h}
	admin.expect("POST", "/api/setup", setupJSON("admin", "password1"), 201)
	admin.expect("POST", "/api/users", `{"username":"bob","password":"password2"}`, 201)
	login := func() *client {
		c := &client{t: t, h: h}
		c.expect("POST", "/api/auth/login", `{"username":"bob","password":"password2"}`, 200)
		return c
	}
	return admin, login
}

func TestUserAdministration(t *testing.T) {
	admin, loginBob := newAdminAndBob(t)
	h := admin.h
	bob := loginBob()
	anon := &client{t: t, h: h}

	endpoints := []struct{ method, path, body string }{
		{"PATCH", "/api/users/1", `{"disabled":true}`},
		{"DELETE", "/api/users/1", `{}`},
		{"PUT", "/api/users/1/password", `{"password":"password9"}`},
		{"DELETE", "/api/users/1/sessions", `{}`},
	}
	for _, ep := range endpoints {
		anon.expect(ep.method, ep.path, ep.body, 401)
		bob.expect(ep.method, ep.path, ep.body, 403)
	}

	// Unknown and malformed ids.
	for _, id := range []string{"99", "abc", "0", "-1", "01", "+1", "9999999999999999999"} {
		for _, ep := range endpoints {
			path := "/api/users/" + id + ep.path[len("/api/users/1"):]
			if res := admin.expect(ep.method, path, ep.body, 404); res.body["error"] != "user not found" {
				t.Fatalf("%s %s: body %s", ep.method, path, res.raw)
			}
		}
	}

	// Admins cannot disable or delete themselves, nor reset their own password
	// (that would skip the current-password check).
	for _, ep := range endpoints[:2] {
		if res := admin.expect(ep.method, ep.path, ep.body, 409); res.body["error"] != "you cannot disable or delete your own account" {
			t.Fatalf("%s %s: body %s", ep.method, ep.path, res.raw)
		}
	}
	if res := admin.expect("PUT", "/api/users/1/password", `{"password":"password9"}`, 409); res.body["error"] != "use your account page to change your own password" {
		t.Fatalf("self reset: body %s", res.raw)
	}
	admin.expect("GET", "/api/auth/me", "", 200)
	admin2 := &client{t: t, h: h}
	admin2.expect("POST", "/api/auth/login", `{"username":"admin","password":"password1"}`, 200)

	// Body validation.
	for _, body := range []string{``, `null`, `{}`, `{"disabled":null}`, `{"disabled":"yes"}`, `{"disabled":1}`, `{"disabled":true,"x":1}`} {
		res := admin.expect("PATCH", "/api/users/2", body, 400)
		if body == `{}` || body == `{"disabled":null}` || body == `{"disabled":"yes"}` {
			if res.body["error"] != `"disabled" must be true or false` {
				t.Fatalf("%s: error %s", body, res.raw)
			}
		}
	}
	admin.expect("PUT", "/api/users/2/password", `{"password":"short"}`, 400)
	admin.expect("PUT", "/api/users/2/password", `{}`, 400)
	bob.expect("GET", "/api/auth/me", "", 200)

	// Disable: sessions end, login fails like wrong credentials.
	bob2 := loginBob()
	res := admin.expect("PATCH", "/api/users/2", `{"disabled":true}`, 200)
	if userField(t, res, "username") != "bob" || userField(t, res, "disabled") != true {
		t.Fatalf("disable body %s", res.raw)
	}
	bob.expect("GET", "/api/auth/me", "", 401)
	bob2.expect("GET", "/api/auth/me", "", 401)
	if res := anon.expect("POST", "/api/auth/login", `{"username":"bob","password":"password2"}`, 401); res.body["error"] != "invalid username or password" {
		t.Fatalf("disabled login body %s", res.raw)
	}
	res = admin.expect("GET", "/api/users", "", 200)
	if users, _ := res.body["users"].([]any); len(users) != 2 || users[1].(map[string]any)["disabled"] != true {
		t.Fatalf("users body %s", res.raw)
	}
	res = admin.expect("PATCH", "/api/users/2", `{"disabled":false}`, 200)
	if userField(t, res, "disabled") != false {
		t.Fatalf("enable body %s", res.raw)
	}
	bob = loginBob()

	// Reset another user's password: all their sessions end.
	admin.expect("PUT", "/api/users/2/password", `{"password":"new-password"}`, 204)
	bob.expect("GET", "/api/auth/me", "", 401)
	anon.expect("POST", "/api/auth/login", `{"username":"bob","password":"password2"}`, 401)
	bob.expect("POST", "/api/auth/login", `{"username":"bob","password":"new-password"}`, 200)

	// Sign a user out everywhere.
	admin.expect("DELETE", "/api/users/2/sessions", `{}`, 204)
	bob.expect("GET", "/api/auth/me", "", 401)
	admin.expect("GET", "/api/auth/me", "", 200)

	// Delete: the account and its sessions are gone.
	bob.expect("POST", "/api/auth/login", `{"username":"bob","password":"new-password"}`, 200)
	admin.expect("DELETE", "/api/users/2", `{}`, 204)
	bob.expect("GET", "/api/auth/me", "", 401)
	admin.expect("DELETE", "/api/users/2", `{}`, 404)
	res = admin.expect("GET", "/api/users", "", 200)
	if users, _ := res.body["users"].([]any); len(users) != 1 {
		t.Fatalf("users body %s", res.raw)
	}

	// Signing yourself out everywhere includes this session.
	if res := admin.expect("DELETE", "/api/users/1/sessions", `{}`, 204); admin.session != "" {
		t.Fatalf("cookie not cleared: %v", res.header)
	}
	admin2.expect("GET", "/api/auth/me", "", 401)
}

func TestLastActiveAdmin(t *testing.T) {
	h := newHandler(t)
	a := &client{t: t, h: h}
	a.expect("POST", "/api/setup", setupJSON("ann", "password1"), 201)
	a.expect("POST", "/api/users", `{"username":"ben","password":"password2","role":"admin"}`, 201)
	b := &client{t: t, h: h}
	b.expect("POST", "/api/auth/login", `{"username":"ben","password":"password2"}`, 200)

	// Both admins try to disable each other at once: exactly one succeeds, the
	// other is refused (409) or already signed out (401).
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, c := range []*client{a, b} {
		wg.Go(func() { codes[i] = c.do("PATCH", fmt.Sprintf("/api/users/%d", 2-i), `{"disabled":true}`, nil).status })
	}
	wg.Wait()
	if ok := (codes[0] == 200) != (codes[1] == 200); !ok || slices.Contains(codes, 500) {
		t.Fatalf("status codes %v", codes)
	}
	res := a.do("GET", "/api/users", "", nil)
	if res.status != 200 {
		res = b.expect("GET", "/api/users", "", 200)
	}
	active := 0
	for _, u := range res.body["users"].([]any) {
		if u.(map[string]any)["disabled"] == false {
			active++
		}
	}
	if active != 1 {
		t.Fatalf("active admins = %d (%s)", active, res.raw)
	}
}

func TestAccountSelfService(t *testing.T) {
	admin, loginBob := newAdminAndBob(t)
	bob, bob2 := loginBob(), loginBob()
	anon := &client{t: t, h: admin.h}
	anon.expect("PUT", "/api/auth/password", `{"currentPassword":"password2","newPassword":"new-password"}`, 401)
	anon.expect("DELETE", "/api/auth/sessions", `{}`, 401)

	// Failures leave every session alone.
	if res := bob.expect("PUT", "/api/auth/password", `{"currentPassword":"wrong-pass","newPassword":"new-password"}`, 403); res.body["error"] != "current password is incorrect" {
		t.Fatalf("403 body %s", res.raw)
	}
	bob.expect("PUT", "/api/auth/password", `{"currentPassword":"password2","newPassword":"short"}`, 400)
	bob.expect("PUT", "/api/auth/password", `{"currentPassword":"password2"}`, 400)
	bob.expect("PUT", "/api/auth/password", `{"currentPassword":"password2","newPassword":"new-password","x":1}`, 400)
	bob2.expect("GET", "/api/auth/me", "", 200)

	// Success ends every old session; the caller gets a new cookie.
	old := bob.session
	bob.expect("PUT", "/api/auth/password", `{"currentPassword":"password2","newPassword":"new-password"}`, 204)
	if bob.session == "" || bob.session == old {
		t.Fatal("session not rotated")
	}
	bob.expect("GET", "/api/auth/me", "", 200)
	bob2.expect("GET", "/api/auth/me", "", 401)
	(&client{t: t, h: admin.h, session: old}).expect("GET", "/api/auth/me", "", 401)
	anon.expect("POST", "/api/auth/login", `{"username":"bob","password":"password2"}`, 401)
	bob2.expect("POST", "/api/auth/login", `{"username":"bob","password":"new-password"}`, 200)
	admin.expect("GET", "/api/auth/me", "", 200)

	// Sign out other devices: the current session is rotated too.
	old = bob.session
	bob.expect("DELETE", "/api/auth/sessions", `{}`, 204)
	if bob.session == "" || bob.session == old {
		t.Fatal("session not rotated")
	}
	bob.expect("GET", "/api/auth/me", "", 200)
	bob2.expect("GET", "/api/auth/me", "", 401)
	(&client{t: t, h: admin.h, session: old}).expect("GET", "/api/auth/me", "", 401)
}

func TestChangePasswordRateLimit(t *testing.T) {
	t.Run("failed logins by others do not block it", func(t *testing.T) {
		_, loginBob := newAdminAndBob(t)
		bob := loginBob()
		for i := range httpapi.DefaultLoginMaxFailures {
			c := &client{t: t, h: bob.h, addr: fmt.Sprintf("203.0.113.%d:1", i+1)}
			c.expect("POST", "/api/auth/login", `{"username":"bob","password":"wrong-pass"}`, 401)
		}
		(&client{t: t, h: bob.h, addr: "203.0.113.99:1"}).expect("POST", "/api/auth/login", `{"username":"bob","password":"password2"}`, 429)
		bob.expect("PUT", "/api/auth/password", `{"currentPassword":"password2","newPassword":"new-password"}`, 204)
	})

	t.Run("wrong current passwords are limited and count as failed logins", func(t *testing.T) {
		_, loginBob := newAdminAndBob(t)
		bob := loginBob()
		for range httpapi.DefaultLoginMaxFailures {
			bob.expect("PUT", "/api/auth/password", `{"currentPassword":"wrong-pass","newPassword":"other-password"}`, 403)
		}
		res := bob.expect("PUT", "/api/auth/password", `{"currentPassword":"password2","newPassword":"other-password"}`, 429)
		if res.header.Get("Retry-After") == "" {
			t.Fatal("missing Retry-After")
		}
		bob.expect("GET", "/api/auth/me", "", 200)
		(&client{t: t, h: bob.h, addr: "203.0.113.50:1"}).expect("POST", "/api/auth/login", `{"username":"bob","password":"password2"}`, 429)
	})
}
