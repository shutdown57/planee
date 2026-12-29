package authz

import (
	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
)

const rules = `
[request_definition]
r = role, scope, act

[policy_definition]
p = role, scope, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.role, p.role) && r.scope == p.scope && r.act == p.act
`

// New loads immutable permissions. Membership is resolved from PostgreSQL
// before each enforcement call, so replicas never cache users' role grants.
func New() (*casbin.SyncedEnforcer, error) {
	m, err := model.NewModelFromString(rules)
	if err != nil {
		return nil, err
	}
	enforcer, err := casbin.NewSyncedEnforcer(m)
	if err != nil {
		return nil, err
	}
	enforcer.EnableAutoSave(false)
	_, err = enforcer.AddPolicies([][]string{
		{"member", "workspace", "read"},
		{"member", "workspace", "chat"},
		{"admin", "workspace", "invite"},
		{"admin", "workspace", "remove"},
		{"admin", "workspace", "create-project"},
		{"admin", "workspace", "audit"},
		{"owner", "workspace", "roles"},
		{"owner", "workspace", "transfer"},
		{"owner", "workspace", "settings"},
		{"owner", "workspace", "delete"},
		{"owner", "workspace", "recover-project"},
		{"platform_admin", "workspace", "read"},
		{"platform_admin", "workspace", "settings"},
		{"platform_admin", "workspace", "delete"},
		{"platform_admin", "workspace", "invite"},
		{"platform_admin", "workspace", "remove"},
		{"platform_admin", "workspace", "roles"},
		{"platform_admin", "workspace", "transfer"},
		{"platform_admin", "workspace", "audit"},
		{"platform_admin", "platform", "users"},
		{"contributor", "project", "read"},
		{"contributor", "project", "work"},
		{"contributor", "project", "chat"},
		{"manager", "project", "manage"},
	})
	if err != nil {
		return nil, err
	}
	_, err = enforcer.AddGroupingPolicies([][]string{{"owner", "admin"}, {"admin", "member"}, {"manager", "contributor"}})
	return enforcer, err
}
