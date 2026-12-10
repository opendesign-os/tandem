package models

type Registry struct {
	Permissions []Permission  `json:"permissions" doc:"Every permission, written <domain>.<resource>.<action>"`
	Roles       []Preset      `json:"roles" doc:"Predefined roles; display names are role.<slug> in the language packs"`
	Scopes      []ScopeType   `json:"scopes" doc:"Scope types a binding can use"`
	Settings    []SettingType `json:"settings" doc:"Settings that can be set on the organization, units and projects; display names are setting.<key>"`
	Labels      []LabelType   `json:"labels" doc:"Labels kept on business records"`
}

type Permission struct {
	Name       string   `json:"name" doc:"Permission, such as iam.units.write; display name is permission.<name>"`
	Scopes     []string `json:"scopes" doc:"Scope types it can be bound on: organization, unit, project, self, reports, or system for the system area"`
	Principals []string `json:"principals" doc:"Principals it can be bound to: user, group and key"`
	Issuer     *string  `json:"issuer" nullable:"true" doc:"Keys carry the permission only when a system key holding this permission issues them; null when no such condition applies"`
	Lasting    bool     `json:"lasting" doc:"A key carrying only lasting permissions may have no expiry"`
}

type Preset struct {
	Slug        string   `json:"slug" doc:"Role slug"`
	Permissions []string `json:"permissions" doc:"Permissions of the role"`
	Implicit    bool     `json:"implicit" doc:"Implied on every member's self and not bindable, true for the member role"`
}

type ScopeType struct {
	Name     string  `json:"name" doc:"Scope type, written as it is or as <name>:<value>"`
	Object   *string `json:"object" nullable:"true" doc:"What the value names: unit (a slug path) or project (a slug); null when the scope takes no value"`
	Relative bool    `json:"relative" doc:"Without a value the scope is resolved from the caller: self, reports, and unit for the caller's unit"`
}

type SettingType struct {
	Key       string   `json:"key" doc:"Setting key"`
	Category  string   `json:"category" enum:"plugin,reports" doc:"plugin settings reach the plugin through /v1/config and start from the member of the token; reports settings start from the chosen report scope"`
	Type      string   `json:"type" enum:"bool,integer,number,string,enum,timezone,version" doc:"Value type"`
	Default   any      `json:"default" doc:"Value when no node on the chain sets it"`
	Minimum   *float64 `json:"minimum" nullable:"true" doc:"Smallest value of a number or integer"`
	Maximum   *float64 `json:"maximum" nullable:"true" doc:"Largest value of a number or integer"`
	Exclusive bool     `json:"exclusive_minimum" doc:"Whether the minimum itself is excluded"`
	Options   []string `json:"options" doc:"Values of an enum"`
	Nodes     []string `json:"nodes" doc:"Node types it can be set on: organization, unit, project"`
}

type LabelType struct {
	Key    string `json:"key" doc:"Label key"`
	Source string `json:"source" doc:"Who reports the label"`
	Length int    `json:"length" doc:"Longest value"`
	Rules  bool   `json:"rules" doc:"Whether attribution rules can match it"`
}
