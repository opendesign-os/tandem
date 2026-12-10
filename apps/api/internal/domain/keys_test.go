package domain

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func predefined() Roles {
	roles := Roles{}
	for _, role := range Catalog.Roles {
		if !role.Implicit {
			roles[role.Slug] = role.Permissions
		}
	}
	return roles
}

func everything(string) bool { return true }

func TestNarrow(t *testing.T) {
	key := Key{Level: LevelUser, Permissions: []string{ReportsRead, MembersRead}}
	held := []string{ReportsRead, TokensRead, MembersRead, ConversationsRead}
	got := key.Narrow(held)
	if !slices.Equal(got, []string{ReportsRead, MembersRead}) {
		t.Fatalf("narrowed to %v", got)
	}
	if len(held) != 4 {
		t.Fatalf("the input changed to %v", held)
	}
}

func TestPersonal(t *testing.T) {
	cases := []struct {
		key  Key
		want bool
	}{
		{Key{Level: LevelUser, Issuer: LevelSystem}, true},
		{Key{Level: LevelUser}, false},
		{Key{Level: LevelUser, Issuer: LevelOrganization}, false},
		{Key{Level: LevelOrganization, Issuer: LevelSystem}, false},
	}
	for _, c := range cases {
		if got := c.key.Personal(); got != c.want {
			t.Errorf("a %s key issued by %q: %v", c.key.Level, c.key.Issuer, got)
		}
	}
}

func TestGrantSubset(t *testing.T) {
	issuer := Key{Level: LevelOrganization, Permissions: []string{ReportsRead, MembersRead, TokensRead}}
	member := []string{ReportsRead, TokensRead, DeletionsRead}
	grant := Grant{Level: LevelUser, Issuer: issuer, Allowed: func(name string) bool { return issuer.Holds(name) && slices.Contains(member, name) }}

	grant.Requested = []string{TokensRead, ReportsRead, ReportsRead}
	got, err := grant.Permissions()
	if err != nil || !slices.Equal(got, []string{ReportsRead, TokensRead}) {
		t.Fatalf("subset gave %v, %v", got, err)
	}

	grant.Requested = []string{ReportsRead, MembersRead}
	var denial Denial
	if _, err := grant.Permissions(); !errors.As(err, &denial) || denial.Permission != MembersRead {
		t.Fatalf("a permission the member lacks gave %v", err)
	}

	grant.Requested = []string{TokensWrite}
	if _, err := grant.Permissions(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a permission user keys cannot carry gave %v", err)
	}

	grant.Requested = nil
	got, err = grant.Permissions()
	if err != nil || !slices.Equal(got, []string{ReportsRead, TokensRead}) {
		t.Fatalf("the default gave %v, %v", got, err)
	}

	grant.Allowed = func(string) bool { return false }
	if _, err := grant.Permissions(); !errors.Is(err, ErrForbidden) {
		t.Fatalf("nothing to grant gave %v", err)
	}
}

func TestExpand(t *testing.T) {
	roles := predefined()
	reviewer, err := roles.Expand(RoleReviewer, ScopeOrganization, PrincipalKey)
	if err != nil || !slices.Equal(reviewer, []string{ConversationsRead}) {
		t.Fatalf("reviewer expanded to %v, %v", reviewer, err)
	}
	admin, err := roles.Expand(RoleAdmin, ScopeOrganization, PrincipalKey)
	if err != nil || !slices.Contains(admin, KeysWrite) || !slices.Contains(admin, ReportsExport) || slices.Contains(admin, DeletionsHandle) {
		t.Fatalf("admin expanded to %v, %v", admin, err)
	}
	scim, err := roles.Expand(RoleScim, ScopeOrganization, PrincipalKey)
	if err != nil || !slices.Equal(scim, []string{Scim}) {
		t.Fatalf("scim expanded to %v, %v", scim, err)
	}
	login, err := roles.Expand(RoleLogin, ScopeOrganization, PrincipalKey)
	if err != nil || !slices.Equal(login, []string{LinksWrite}) {
		t.Fatalf("login expanded to %v, %v", login, err)
	}
	if _, err := roles.Expand(RoleScim, ScopeOrganization, PrincipalUser); !errors.Is(err, ErrInvalid) {
		t.Fatalf("scim for a user gave %v", err)
	}
	if _, err := roles.Expand(RoleMember, ScopeOrganization, PrincipalKey); !errors.Is(err, ErrInvalid) {
		t.Fatalf("the implicit member role gave %v", err)
	}
}

func TestConversations(t *testing.T) {
	trusted := Key{Level: LevelSystem, Permissions: []string{Keys, Conversations}}
	plain := Key{Level: LevelSystem, Permissions: []string{Keys}}
	cases := []struct {
		name   string
		issuer Key
		allow  bool
	}{
		{"issued by a system key holding system.conversations.read", trusted, true},
		{"issued by a system key without system.conversations.read", plain, false},
		{"created on the website", Key{}, false},
		{"issued by an organization key", Key{Level: LevelOrganization, Permissions: []string{KeysWrite, ConversationsRead, Conversations}}, false},
	}
	for _, c := range cases {
		for _, level := range []Level{LevelOrganization, LevelUser} {
			got, err := Grant{Level: level, Issuer: c.issuer, Requested: []string{ConversationsRead, ReportsRead}, Allowed: everything}.Permissions()
			var denial Denial
			switch {
			case c.allow && (err != nil || !slices.Equal(got, []string{ConversationsRead, ReportsRead})):
				t.Errorf("%s, %s key: %v, %v", c.name, level, got, err)
			case !c.allow && (!errors.As(err, &denial) || denial.Permission != Conversations):
				t.Errorf("%s, %s key: %v", c.name, level, err)
			}
			defaults, err := Grant{Level: level, Issuer: c.issuer, Allowed: everything}.Permissions()
			if err != nil || slices.Contains(defaults, ConversationsRead) != c.allow {
				t.Errorf("%s, %s key by default: %v, %v", c.name, level, defaults, err)
			}
		}
	}
	reviewer, _ := predefined().Expand(RoleReviewer, ScopeOrganization, PrincipalKey)
	if _, err := (Grant{Level: LevelOrganization, Issuer: plain, Requested: reviewer, Allowed: everything}).Permissions(); err == nil {
		t.Error("the reviewer role passed without system.conversations.read")
	}
}

func TestExpiry(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	if got, err := LevelSystem.Expiry(nil, now, false); got != nil || err != nil {
		t.Fatalf("system default gave %v, %v", got, err)
	}
	if got, err := LevelUser.Expiry(nil, now, false); err != nil || !got.Equal(now.AddDate(0, 0, MaximumKeyDays)) {
		t.Fatalf("user default gave %v, %v", got, err)
	}
	if got, err := LevelOrganization.Expiry(nil, now, true); got != nil || err != nil {
		t.Fatalf("lasting organization default gave %v, %v", got, err)
	}
	soon := now.Add(90 * time.Minute)
	if got, err := LevelOrganization.Expiry(&soon, now, true); err != nil || !got.Equal(soon) {
		t.Fatalf("90 minutes gave %v, %v", got, err)
	}
	for _, moment := range []time.Time{now, now.Add(-time.Hour), now.AddDate(0, 0, MaximumKeyDays+1)} {
		if _, err := LevelUser.Expiry(&moment, now, false); !errors.Is(err, ErrInvalid) {
			t.Errorf("%v gave %v", moment, err)
		}
	}
}

func TestIssuer(t *testing.T) {
	personal := Key{ID: "personal", Level: LevelUser, Issuer: LevelSystem}
	issued := Key{ID: "issued", Level: LevelUser, Issuer: LevelOrganization}
	organization := Key{ID: "organization", Level: LevelOrganization, Issuer: LevelSystem}
	system := Key{ID: "system", Level: LevelSystem}
	cases := []struct {
		name  string
		actor Actor
		want  string
	}{
		{"a person", Viewer{Member: "member"}, ""},
		{"a personal key on the website", Viewer{Member: "member", Key: &personal}, ""},
		{"another user key on the website", Viewer{Member: "member", Key: &issued}, "issued"},
		{"an organization key on the website", Viewer{Key: &organization}, "organization"},
		{"a system key on /v1", system, "system"},
		{"the command line", System{}, ""},
	}
	for _, c := range cases {
		key, ok := Issuer(c.actor)
		if ok != (c.want != "") || key.ID != c.want && ok {
			t.Errorf("%s: %q, %v", c.name, key.ID, ok)
		}
	}
}

func TestUses(t *testing.T) {
	organization := Key{Level: LevelOrganization, Permissions: []string{KeysWrite, MembersWrite}}
	personal := Key{Level: LevelUser, Issuer: LevelSystem, Permissions: []string{ReportsRead, KeysWrite}}
	issued := Key{Level: LevelUser, Issuer: LevelOrganization, Permissions: []string{ReportsRead, KeysWrite, TokensRevoke}}
	whole, self := Scope{Type: ScopeOrganization}, Scope{Type: ScopeSelf}
	cases := []struct {
		name       string
		key        Key
		permission string
		scope      Scope
		want       bool
	}{
		{"no key creates organization keys on the website", organization, KeysWrite, whole, false},
		{"an organization key uses what it carries", organization, MembersWrite, whole, true},
		{"an organization key uses nothing else", organization, GroupsWrite, whole, false},
		{"a personal key creates its member's keys", personal, KeysWrite, self, true},
		{"a personal key confirms devices like the member", personal, TokensWrite, self, true},
		{"a personal key cannot create organization keys", personal, KeysWrite, whole, false},
		{"a personal key reads within its permissions", personal, ReportsRead, self, true},
		{"another user key does not act on the member's own rights", issued, KeysWrite, self, false},
		{"another user key does not revoke the member's tokens", issued, TokensRevoke, self, false},
		{"another user key reads within its permissions", issued, ReportsRead, self, true},
	}
	for _, c := range cases {
		if got := c.key.Uses(c.permission, c.scope); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
