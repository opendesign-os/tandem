package domain

import (
	"fmt"
	"hash/crc32"
	"slices"
	"strings"
	"time"
)

type Level string

const (
	LevelSystem       Level = "system"
	LevelOrganization Level = "organization"
	LevelUser         Level = "user"
)

const MaximumKeyDays = 365

const (
	keyRandom   = 32
	keyChecksum = 6
)

var prefixes = map[Level]string{LevelSystem: "tdm_sys_", LevelOrganization: "tdm_org_", LevelUser: "tdm_usr_"}

type Key struct {
	ID           string
	Name         string
	Level        Level
	Issuer       Level
	Organization string
	Member       string
	Email        string
	Permissions  []string
	Expires      *time.Time
}

func (k Key) Label() string {
	return "key:" + k.ID
}

func (k Key) Holds(permission string) bool {
	return slices.Contains(k.Permissions, permission)
}

func (k Key) Personal() bool {
	return k.Level == LevelUser && k.Issuer == LevelSystem
}

func Issuer(actor Actor) (Key, bool) {
	key, issued := actor.(Key)
	if viewer, viewed := actor.(Viewer); viewed && viewer.Key != nil {
		key, issued = *viewer.Key, true
	}
	return key, issued && !key.Personal()
}

func (k Key) Uses(permission string, scope Scope) bool {
	switch {
	case permission == KeysWrite && scope.Type == ScopeOrganization:
		return false
	case scope.Type == ScopeSelf && slices.Contains(Catalog.Own, permission):
		return k.Personal()
	}
	return k.Holds(permission)
}

func (k Key) Narrow(permissions []string) []string {
	return slices.DeleteFunc(slices.Clone(permissions), func(name string) bool { return !k.Holds(name) })
}

func (k Key) Grants(permission string) bool {
	required, gated := Catalog.Issuers[permission]
	return !gated || k.Level == LevelSystem && k.Holds(required)
}

type Grant struct {
	Level     Level
	Issuer    Key
	Requested []string
	Allowed   func(string) bool
}

func (g Grant) Permissions() ([]string, error) {
	if g.Requested == nil {
		var granted []string
		for _, permission := range Catalog.Permissions {
			if g.Level.Carries(permission) && g.Issuer.Grants(permission.Name) && g.Allowed(permission.Name) {
				granted = append(granted, permission.Name)
			}
		}
		if len(granted) == 0 {
			return nil, Forbidden("The issuer can grant none of these permissions")
		}
		slices.Sort(granted)
		return granted, nil
	}
	permissions := slices.Clone(g.Requested)
	slices.Sort(permissions)
	permissions = slices.Compact(permissions)
	for _, name := range permissions {
		permission, found := Catalog.Permission(name)
		switch {
		case !found || !g.Level.Carries(permission):
			return nil, Invalid(fmt.Sprintf("%s is not a permission %s keys can carry", name, g.Level))
		case !g.Issuer.Grants(name):
			return nil, Denial{Permission: Catalog.Issuers[name]}
		case !g.Allowed(name):
			return nil, Denial{Permission: name}
		}
	}
	return permissions, nil
}

func (l Level) Expiry(requested *time.Time, now time.Time, lasting bool) (*time.Time, error) {
	latest := now.AddDate(0, 0, MaximumKeyDays)
	switch {
	case requested == nil && (l == LevelSystem || lasting):
		return nil, nil
	case requested == nil:
		requested = &latest
	case !requested.After(now) || requested.After(latest):
		return nil, Invalid(fmt.Sprintf("expires_at must be in the future and at most %d days ahead", MaximumKeyDays))
	}
	moment := requested.UTC().Truncate(time.Second)
	return &moment, nil
}

func (l Level) Carries(permission Permission) bool {
	switch l {
	case LevelSystem:
		return permission.System()
	case LevelOrganization:
		return permission.Bindable(ScopeOrganization, PrincipalKey)
	case LevelUser:
		return !permission.System() && slices.Contains(permission.Principals, PrincipalKey)
	}
	return false
}

func Mint(level Level) string {
	body := prefixes[level] + Random(keyRandom)
	return body + checksum(body)
}

func IsKey(secret string) bool {
	for _, prefix := range prefixes {
		rest, found := strings.CutPrefix(secret, prefix)
		if !found {
			continue
		}
		if len(rest) != keyRandom+keyChecksum || !base62(rest) {
			return false
		}
		split := len(secret) - keyChecksum
		return checksum(secret[:split]) == secret[split:]
	}
	return false
}

func checksum(body string) string {
	value := crc32.ChecksumIEEE([]byte(body))
	digits := make([]byte, keyChecksum)
	for i := len(digits) - 1; i >= 0; i-- {
		digits[i] = alphabet[value%62]
		value /= 62
	}
	return string(digits)
}
