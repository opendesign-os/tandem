package domain

import (
	"context"
	"fmt"
	"maps"
	"slices"
)

type Registry struct {
	Permissions   []Permission
	Roles         []Role
	Scopes        []ScopeType
	Settings      []Setting
	Labels        []Label
	Sources       []Source
	Members       Members
	Issuers       map[string]string
	Own           []string
	Impersonation []string
	Lasting       []string
}

type Roles map[string][]string

type Permission struct {
	Name       string
	Scopes     []string
	Principals []string
}

type Role struct {
	Slug        string
	Permissions []string
	Implicit    bool
}

type ScopeType struct {
	Name     string
	Object   string
	Relative bool
	Resolve  func(Subject, Object) (Coverage, error)
}

type Label struct {
	Key    string
	Source string
	Length int
	Rules  bool
}

type Source struct {
	Name   string
	Writer string
	Owns   []string
}

type Members struct {
	Timezone   string
	Deactivate func(context.Context, Effects, string, string) error
}

type Effects interface {
	RevokeTokens(ctx context.Context, organization, member string) error
}

type Subject interface {
	Member() string
	Unit() (string, error)
	Reports() ([]string, error)
}

type Object struct {
	ID   int64
	Path string
}

var Catalog = merge(iam, tandem)

func merge(registries ...Registry) Registry {
	all := Registry{Issuers: map[string]string{}}
	for _, r := range registries {
		maps.Copy(all.Issuers, r.Issuers)
		all.Own = append(all.Own, r.Own...)
		all.Impersonation = append(all.Impersonation, r.Impersonation...)
		all.Lasting = append(all.Lasting, r.Lasting...)
		all.Permissions = append(all.Permissions, r.Permissions...)
		all.Roles = append(all.Roles, r.Roles...)
		all.Scopes = append(all.Scopes, r.Scopes...)
		all.Settings = append(all.Settings, r.Settings...)
		all.Labels = append(all.Labels, r.Labels...)
		all.Sources = append(all.Sources, r.Sources...)
		if r.Members.Timezone != "" {
			all.Members.Timezone = r.Members.Timezone
		}
		if r.Members.Deactivate != nil {
			all.Members.Deactivate = r.Members.Deactivate
		}
	}
	return all
}

func (r Registry) Permission(name string) (Permission, bool) {
	index := slices.IndexFunc(r.Permissions, func(p Permission) bool { return p.Name == name })
	if index < 0 {
		return Permission{}, false
	}
	return r.Permissions[index], true
}

func (r Registry) Role(slug string) (Role, bool) {
	index := slices.IndexFunc(r.Roles, func(role Role) bool { return role.Slug == slug })
	if index < 0 {
		return Role{}, false
	}
	return r.Roles[index], true
}

func (r Registry) Scope(name string) (ScopeType, bool) {
	index := slices.IndexFunc(r.Scopes, func(s ScopeType) bool { return s.Name == name })
	if index < 0 {
		return ScopeType{}, false
	}
	return r.Scopes[index], true
}

func (r Registry) Setting(key string) (Setting, bool) {
	index := slices.IndexFunc(r.Settings, func(s Setting) bool { return s.Key == key })
	if index < 0 {
		return Setting{}, false
	}
	return r.Settings[index], true
}

func (r Registry) Label(key string) (Label, bool) {
	index := slices.IndexFunc(r.Labels, func(l Label) bool { return l.Key == key })
	if index < 0 {
		return Label{}, false
	}
	return r.Labels[index], true
}

func (r Registry) Source(name string) (Source, bool) {
	index := slices.IndexFunc(r.Sources, func(s Source) bool { return s.Name == name })
	if index < 0 {
		return Source{}, false
	}
	return r.Sources[index], true
}

func (r Registry) Writes(writer string) Source {
	index := slices.IndexFunc(r.Sources, func(s Source) bool { return s.Writer == writer })
	if index < 0 {
		return Source{}
	}
	return r.Sources[index]
}

func (p Permission) Bindable(scope, principal string) bool {
	return slices.Contains(p.Scopes, scope) && slices.Contains(p.Principals, principal)
}

func (p Permission) System() bool {
	return slices.Contains(p.Scopes, ScopeSystem)
}

func (r Registry) Lasts(permissions []string) bool {
	return len(permissions) > 0 && !slices.ContainsFunc(permissions, func(name string) bool { return !slices.Contains(r.Lasting, name) })
}

func (p Permission) Exclusive() bool {
	return len(p.Principals) == 1 && p.Principals[0] == PrincipalKey
}

func (r Registry) Effective(permissions []string, scope, principal string) []string {
	effective := []string{}
	for _, name := range permissions {
		if permission, found := r.Permission(name); found && permission.Bindable(scope, principal) && !slices.Contains(effective, name) {
			effective = append(effective, name)
		}
	}
	return effective
}

func (r Roles) Expand(role, scope, principal string) ([]string, error) {
	permissions, known := r[role]
	if !known {
		return nil, Invalid(fmt.Sprintf("Role %s does not exist or cannot be bound", role))
	}
	effective := Catalog.Effective(permissions, scope, principal)
	if len(effective) == 0 {
		return nil, Invalid(fmt.Sprintf("No permission of %s can be bound on %s to a %s", role, scope, principal))
	}
	return effective, nil
}

func (s Source) Owned(field string) bool {
	return slices.Contains(s.Owns, field)
}
