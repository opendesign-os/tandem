package models

import "time"

type Key struct {
	ID           string     `json:"id" format:"uuid" doc:"Key ID"`
	Level        string     `json:"level" enum:"system,organization,user" doc:"Level"`
	Organization *string    `json:"organization" nullable:"true" doc:"Organization the key belongs to, null for system keys"`
	Member       *string    `json:"member" nullable:"true" format:"uuid" doc:"Member ID the key belongs to, only for user keys"`
	Email        *string    `json:"email" nullable:"true" doc:"Email of the member, only for user keys"`
	Name         string     `json:"name" doc:"Name"`
	Hint         string     `json:"hint" doc:"Last 4 characters of the key"`
	Permissions  []string   `json:"permissions" doc:"Permissions carried by the key"`
	Creator      *string    `json:"creator" nullable:"true" doc:"Who created the key: user:<member ID>, admin for the administrator, system for the command line; null when an API key issued it"`
	CreatorName  *string    `json:"creator_name" nullable:"true" doc:"Name of the member who created the key, null otherwise"`
	Issuer       *Issuer    `json:"issuer,omitempty" doc:"The API key that issued this key, absent when a person or the command line created it or the issuing key has been deleted"`
	Created      time.Time  `json:"created_at" doc:"Creation time"`
	Expires      *time.Time `json:"expires_at" nullable:"true" doc:"Expiry time, null when the key does not expire"`
	Used         *time.Time `json:"used_at" nullable:"true" doc:"Last use, null when never used"`
}

type Issuer struct {
	ID   string `json:"id" format:"uuid" doc:"Key ID"`
	Name string `json:"name" doc:"Name"`
}

type KeyInput struct {
	Name    string     `json:"name" minLength:"1" maxLength:"100" doc:"Name"`
	Expires *time.Time `json:"expires_at,omitempty" doc:"Expiry time, at most 365 days ahead; when omitted, system keys and keys carrying only lasting permissions, such as tandem.events.write, do not expire, and other organization and user keys expire after 365 days"`
}

type SystemKeyInput struct {
	KeyInput
	Permissions []string `json:"permissions" minItems:"1" uniqueItems:"true" doc:"System permissions the key carries"`
}

type OrganizationKeyInput struct {
	KeyInput
	Roles []string `json:"roles" minItems:"1" uniqueItems:"true" doc:"Slugs of predefined or custom roles; the key carries their permissions that can be bound on the organization to a key, within what its creator has"`
}

type UserKeyInput struct {
	KeyInput
	Permissions []string `json:"permissions,omitempty" minItems:"1" uniqueItems:"true" doc:"Permissions the key carries, among those the member holds now in some scope and the creator may grant; all of them when omitted"`
}

type IssuedKey struct {
	ID          string     `json:"id" format:"uuid" doc:"Key ID"`
	Key         string     `json:"key" doc:"The full key, returned only this once"`
	Permissions []string   `json:"permissions" doc:"Permissions"`
	Expires     *time.Time `json:"expires_at" nullable:"true" doc:"Expiry time, null when the key does not expire"`
}

type Caller struct {
	ID           string     `json:"id" format:"uuid" doc:"Key ID"`
	Name         string     `json:"name" doc:"Name"`
	Level        string     `json:"level" enum:"system,organization,user" doc:"Level of the calling key"`
	Organization *string    `json:"organization" nullable:"true" doc:"Organization of the key, null for system keys"`
	Member       *string    `json:"member" nullable:"true" format:"uuid" doc:"Member ID of the key, only for user keys"`
	Permissions  []string   `json:"permissions" doc:"Permissions carried by the key"`
	Expires      *time.Time `json:"expires_at" nullable:"true" doc:"Expiry time, null when the key does not expire"`
}

type KeyPath struct {
	ID string `path:"id" format:"uuid" doc:"Key ID"`
}

type Request[T any] struct {
	Body T
}

type OrganizationKeyRequest struct {
	OrganizationPath
	Body OrganizationKeyInput
}

type MemberKeyRequest struct {
	OrganizationPath
	MemberPath
	Body UserKeyInput
}

type Sync struct {
	URL     string `json:"url" format:"uri" doc:"SCIM base URL to enter at the identity provider"`
	Keys    []Key  `json:"keys" doc:"Keys of the organization that carry iam.scim"`
	Members int64  `json:"members" doc:"Members maintained by SCIM"`
	Groups  int64  `json:"groups" doc:"Groups maintained by SCIM"`
}

type KeysInput struct {
	Window
	Sort       string   `query:"sort" enum:"name,-name,created_at,-created_at,expires_at,-expires_at,used_at,-used_at" default:"-created_at" doc:"Field to sort by, - in front for descending; the ID breaks ties"`
	Q          string   `query:"q" maxLength:"200" search:"name,hint,email,creator" doc:"Case-insensitive search in name, hint, email, creator"`
	Level      []string `query:"level" enum:"system,organization,user" facet:"true" doc:"system, organization, user"`
	Issued     []string `query:"issued" enum:"true,false" facet:"true" doc:"true for keys another key issued, false for keys a person or the command line created"`
	Permission []string `query:"permission" doc:"Only keys that carry any of these permissions"`
}
