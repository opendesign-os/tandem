package domain

import (
	"errors"
	"slices"
	"testing"
)

func TestSessionsDelete(t *testing.T) {
	permission, found := Catalog.Permission(SessionsDelete)
	if !found {
		t.Fatal("tandem.sessions.delete is not declared")
	}
	if !permission.Bindable(ScopeOrganization, PrincipalUser) || permission.Bindable(ScopeUnit, PrincipalUser) || permission.Bindable(ScopeOrganization, PrincipalKey) {
		t.Fatalf("bindable on %v to %v", permission.Scopes, permission.Principals)
	}
	if LevelUser.Carries(permission) || LevelOrganization.Carries(permission) {
		t.Fatal("a key can carry tandem.sessions.delete")
	}
	var holders []string
	for _, role := range Catalog.Roles {
		if slices.Contains(role.Permissions, SessionsDelete) {
			holders = append(holders, role.Slug)
		}
	}
	if !slices.Equal(holders, []string{RoleAdmin}) {
		t.Fatalf("held by %v", holders)
	}
	if !slices.Equal(Catalog.Impersonation, []string{SessionsDelete}) {
		t.Fatalf("impersonation holds %v", Catalog.Impersonation)
	}
}

func TestEventsWrite(t *testing.T) {
	permission, found := Catalog.Permission(EventsWrite)
	if !found {
		t.Fatal("tandem.events.write is not declared")
	}
	if !permission.Bindable(ScopeOrganization, PrincipalKey) || permission.Bindable(ScopeOrganization, PrincipalUser) || permission.Bindable(ScopeUnit, PrincipalKey) {
		t.Fatalf("bindable on %v to %v", permission.Scopes, permission.Principals)
	}
	if !LevelOrganization.Carries(permission) || LevelSystem.Carries(permission) {
		t.Fatal("tandem.events.write is not for organization keys")
	}
	cloud, err := predefined().Expand(RoleCloud, ScopeOrganization, PrincipalKey)
	if err != nil || !slices.Equal(cloud, []string{EventsWrite}) {
		t.Fatalf("cloud expanded to %v, %v", cloud, err)
	}
	if _, err := predefined().Expand(RoleCloud, ScopeOrganization, PrincipalUser); !errors.Is(err, ErrInvalid) {
		t.Fatalf("cloud for a user gave %v", err)
	}
	for _, role := range Catalog.Roles {
		if role.Slug != RoleCloud && slices.Contains(role.Permissions, EventsWrite) {
			t.Fatalf("%s holds tandem.events.write", role.Slug)
		}
	}
	if !Catalog.Lasts([]string{EventsWrite}) || Catalog.Lasts([]string{EventsWrite, Scim}) || Catalog.Lasts(nil) {
		t.Fatal("only keys carrying nothing but tandem.events.write may last")
	}
}

func TestSourceLabels(t *testing.T) {
	for key, length := range map[string]int{Runtime: 16, "entrypoint": 64, "origin": 64} {
		label, found := Catalog.Label(key)
		if !found || label.Length != length || label.Rules || label.Source != "plugin" {
			t.Errorf("label %s is %+v, %v", key, label, found)
		}
	}
}
