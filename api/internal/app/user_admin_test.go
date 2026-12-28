package app

import (
	"os"
	"slices"
	"testing"
)

func TestPlatformAdminManagesUsers(t *testing.T) {
	databaseURL := os.Getenv("PLANEE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	service, err := Open(t.Context(), Config{DatabaseURL: databaseURL, Origin: "http://planee.test", Development: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	server := service.HTTP()
	const password = "temporary passphrase for integration"
	setup := func(name string) (string, string, testUser) {
		t.Helper()
		email := newID() + "@example.test"
		link, err := service.Bootstrap(t.Context(), name+" workspace", email)
		if err != nil {
			t.Fatal(err)
		}
		cookie, user := verifyInvitation(t, server, link, name, "")
		return email, cookie, user
	}
	adminEmail, admin, adminUser := setup("User admin")
	otherEmail, _, otherAdmin := setup("Other admin")
	email, person, user := setup("Managed Person")
	path := "/admin/users/" + user.ID

	for _, call := range [][2]string{{"GET", "/admin/users"}, {"GET", "/admin/audit"}, {"PUT", path + "/suspension"}, {"DELETE", path + "/suspension"}, {"POST", path + "/sign-out"}, {"POST", path + "/password-reset"}} {
		invoke(t, server, admin, call[0], call[1], nil, 403, nil)
		invoke(t, server, "", call[0], call[1], nil, 401, nil)
	}
	for _, address := range []string{adminEmail, otherEmail} {
		if _, err := service.SetPlatformAdmin(t.Context(), address, true); err != nil {
			t.Fatal(err)
		}
	}

	type page struct {
		Items []struct {
			ID, Email     string
			PlatformAdmin bool    `json:"platform_admin"`
			SuspendedAt   *string `json:"suspended_at"`
			LastSignInAt  *string `json:"last_sign_in_at"`
			Workspaces    []string
		}
		NextAfter string `json:"next_after"`
	}
	find := func(query string, want int) page {
		t.Helper()
		var result page
		invoke(t, server, admin, "GET", "/admin/users?"+query, nil, 200, &result)
		if len(result.Items) != want {
			t.Fatalf("%s returned %d accounts, want %d", query, len(result.Items), want)
		}
		return result
	}
	listed := find("q="+email, 1).Items[0]
	if listed.ID != user.ID || listed.PlatformAdmin || listed.LastSignInAt == nil || !slices.Equal(listed.Workspaces, []string{"Managed Person workspace"}) {
		t.Fatalf("unexpected account: %+v", listed)
	}
	find("filter=admin&q="+adminEmail, 1)
	find("filter=admin&q="+email, 0)

	for _, id := range []string{adminUser.ID, otherAdmin.ID} {
		invoke(t, server, admin, "PUT", "/admin/users/"+id+"/suspension", nil, 403, nil)
		invoke(t, server, admin, "POST", "/admin/users/"+id+"/sign-out", nil, 403, nil)
		invoke(t, server, admin, "POST", "/admin/users/"+id+"/password-reset", nil, 403, nil)
	}
	invoke(t, server, admin, "PUT", "/admin/users/"+newID()+"/suspension", nil, 404, nil)

	login := map[string]string{"email": email, "password": password}
	invoke(t, server, admin, "POST", path+"/sign-out", nil, 204, nil)
	invoke(t, server, person, "GET", "/auth/me", nil, 401, nil)
	invoke(t, server, "", "POST", "/auth/login", login, 200, nil)

	var reset struct {
		Link string `json:"reset_link"`
	}
	invoke(t, server, admin, "POST", path+"/password-reset", nil, 200, &reset)
	replaced := tokenFrom(reset.Link)
	invoke(t, server, admin, "POST", path+"/password-reset", nil, 200, &reset)
	invoke(t, server, "", "POST", "/auth/reset-password", map[string]string{"token": replaced, "password": password}, 410, nil)

	invoke(t, server, admin, "PUT", path+"/suspension", nil, 204, nil)
	invoke(t, server, admin, "PUT", path+"/suspension", nil, 204, nil)
	find("filter=suspended&q="+email, 1)
	find("filter=active&q="+email, 0)
	invoke(t, server, "", "POST", "/auth/reset-password", map[string]string{"token": tokenFrom(reset.Link), "password": password}, 410, nil)
	invoke(t, server, "", "POST", "/auth/login", login, 403, nil)
	invoke(t, server, "", "POST", "/auth/login", map[string]string{"email": email, "password": "not the right password"}, 401, nil)
	invoke(t, server, "", "POST", "/auth/forgot-password", map[string]string{"email": email}, 204, nil)
	var resets int
	if err := service.pool.QueryRow(t.Context(), "SELECT count(*) FROM password_resets WHERE user_id = $1", user.ID).Scan(&resets); err != nil || resets != 0 {
		t.Fatalf("a suspended account has %d reset links, err=%v", resets, err)
	}
	invoke(t, server, admin, "POST", path+"/password-reset", nil, 409, nil)
	link, err := service.Bootstrap(t.Context(), "Blocked invitation", email)
	if err != nil {
		t.Fatal(err)
	}
	invoke(t, server, "", "POST", "/auth/accept-invite", map[string]string{"token": tokenFrom(link), "password": password}, 403, nil)
	if _, err := service.SetPlatformAdmin(t.Context(), email, true); err == nil {
		t.Fatal("a suspended account became a Platform Admin")
	}

	invoke(t, server, admin, "DELETE", path+"/suspension", nil, 204, nil)
	invoke(t, server, "", "POST", "/auth/login", login, 200, nil)

	var audit []struct {
		Action, Subject string
		ActorName       *string `json:"actor_name"`
	}
	invoke(t, server, admin, "GET", "/admin/audit", nil, 200, &audit)
	var actions []string
	for _, event := range audit {
		if event.Subject == email {
			actions = append(actions, event.Action)
			if event.ActorName == nil || *event.ActorName != "User admin" {
				t.Fatalf("missing actor on %+v", event)
			}
		}
	}
	if want := []string{"reactivate", "suspend", "password_reset", "password_reset", "sign_out"}; !slices.Equal(actions, want) {
		t.Fatalf("audit = %v, want %v", actions, want)
	}

	if _, err := service.pool.Exec(t.Context(), `INSERT INTO users (id, email, name, password_hash)
SELECT md5($1 || i), $1 || lpad(i::text, 3, '0') || '@page.test', 'Page', '' FROM generate_series(1, 60) i`, user.ID); err != nil {
		t.Fatal(err)
	}
	first := find("q="+user.ID, 50)
	last := find("q="+user.ID+"&after="+first.NextAfter, 10)
	if last.NextAfter != "" || last.Items[0].Email <= first.Items[49].Email {
		t.Fatalf("unexpected second page: %+v", last)
	}
}
