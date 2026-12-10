package domain

import (
	"context"
	"regexp"
	"slices"
)

const (
	ReportsRead       = "tandem.reports.read"
	ReportsExport     = "tandem.reports.export"
	ConversationsRead = "tandem.conversations.read"
	TokensRead        = "tandem.tokens.read"
	TokensWrite       = "tandem.tokens.write"
	TokensRevoke      = "tandem.tokens.revoke"
	DeletionsRead     = "tandem.deletions.read"
	DeletionsWrite    = "tandem.deletions.write"
	DeletionsHandle   = "tandem.deletions.handle"
	SharesWrite       = "tandem.shares.write"
	SilencesRead      = "tandem.silences.read"
	SessionsDelete    = "tandem.sessions.delete"
	EventsWrite       = "tandem.events.write"
	Conversations     = "system.conversations.read"
)

const (
	ContentUpload    = "content_upload"
	CaptureImages    = "capture_images"
	MaxChars         = "max_chars"
	MinPluginVersion = "min_plugin_version"
	ReportTimezone   = "report_timezone"
	HeavyUserRatio   = "heavy_user_ratio"
	LowUsageTurns    = "low_usage_turns"
)

const (
	RoleMember     = "member"
	RoleViewer     = "viewer"
	RoleMaintainer = "maintainer"
	RoleAdmin      = "admin"
	RoleReviewer   = "reviewer"
	RoleCloud      = "cloud"
)

const (
	Runtime      = "runtime"
	RuntimeCloud = "cloud"
)

var (
	version    = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	viewer     = []string{ReportsRead, ReportsExport, MembersRead, UnitsRead, ProjectsRead, GroupsRead}
	maintainer = slices.Concat(viewer, []string{MembersWrite, UnitsWrite, GroupsWrite, ProjectsWrite, RolesRead, BindingsRead, SettingsRead,
		TokensRead, TokensRevoke, DeletionsRead, DeletionsHandle, SilencesRead})
	admin = slices.Concat(maintainer, []string{RolesWrite, BindingsWrite, SettingsWrite, AuditsRead, KeysWrite, SessionsDelete})
)

var tandem = Registry{
	Permissions: []Permission{
		{ReportsRead, []string{ScopeOrganization, ScopeUnit, ScopeProject, ScopeSelf, ScopeReports}, everyone},
		{ReportsExport, []string{ScopeOrganization, ScopeUnit, ScopeProject, ScopeReports}, everyone},
		{ConversationsRead, []string{ScopeOrganization, ScopeUnit, ScopeProject, ScopeReports}, everyone},
		{TokensRead, []string{ScopeOrganization, ScopeUnit, ScopeSelf, ScopeReports}, everyone},
		{TokensWrite, []string{ScopeSelf}, humans},
		{TokensRevoke, []string{ScopeOrganization, ScopeUnit, ScopeSelf, ScopeReports}, everyone},
		{DeletionsRead, []string{ScopeOrganization, ScopeUnit, ScopeSelf, ScopeReports}, everyone},
		{DeletionsWrite, []string{ScopeSelf}, humans},
		{DeletionsHandle, []string{ScopeOrganization, ScopeUnit}, humans},
		{SharesWrite, []string{ScopeSelf}, humans},
		{SilencesRead, []string{ScopeOrganization, ScopeUnit, ScopeReports}, everyone},
		{SessionsDelete, []string{ScopeOrganization}, humans},
		{Conversations, []string{ScopeSystem}, []string{PrincipalKey}},
		{EventsWrite, []string{ScopeOrganization}, []string{PrincipalKey}},
	},
	Issuers:       map[string]string{ConversationsRead: Conversations},
	Own:           []string{TokensWrite, TokensRevoke, DeletionsWrite, SharesWrite},
	Impersonation: []string{SessionsDelete},
	Lasting:       []string{EventsWrite},
	Roles: []Role{
		{Slug: RoleMember, Implicit: true, Permissions: []string{ReportsRead, TokensRead, TokensWrite, TokensRevoke, DeletionsRead, DeletionsWrite, SharesWrite, KeysWrite}},
		{Slug: RoleViewer, Permissions: viewer},
		{Slug: RoleMaintainer, Permissions: maintainer},
		{Slug: RoleAdmin, Permissions: admin},
		{Slug: RoleReviewer, Permissions: []string{ConversationsRead}},
		{Slug: RoleCloud, Permissions: []string{EventsWrite}},
	},
	Settings: []Setting{
		{Key: ContentUpload, Category: CategoryPlugin, Type: TypeBool, Default: true, Nodes: []string{ScopeOrganization, ScopeUnit}},
		{Key: CaptureImages, Category: CategoryPlugin, Type: TypeBool, Default: true, Nodes: []string{ScopeOrganization, ScopeUnit}},
		{Key: MaxChars, Category: CategoryPlugin, Type: TypeInteger, Default: 0, Minimum: new(float64(0)), Maximum: new(float64(200000)), Nodes: []string{ScopeOrganization, ScopeUnit}},
		{Key: MinPluginVersion, Category: CategoryPlugin, Type: TypeVersion, Default: "0.6.0", Pattern: version, Nodes: []string{ScopeOrganization, ScopeUnit}},
		{Key: ReportTimezone, Category: CategoryReports, Type: TypeTimezone, Default: "Asia/Shanghai", Nodes: []string{ScopeOrganization, ScopeUnit, ScopeProject}},
		{Key: HeavyUserRatio, Category: CategoryReports, Type: TypeNumber, Default: 0.2, Minimum: new(float64(0)), Exclusive: true, Maximum: new(0.5), Nodes: []string{ScopeOrganization, ScopeUnit, ScopeProject}},
		{Key: LowUsageTurns, Category: CategoryReports, Type: TypeInteger, Default: 5, Minimum: new(float64(1)), Maximum: new(float64(100)), Nodes: []string{ScopeOrganization, ScopeUnit, ScopeProject}},
	},
	Labels: []Label{
		{Key: "repository", Source: "plugin", Length: 256, Rules: true},
		{Key: "folder", Source: "plugin", Length: 128, Rules: true},
		{Key: "project", Source: "plugin", Length: 128},
		{Key: Runtime, Source: "plugin", Length: 16},
		{Key: "entrypoint", Source: "plugin", Length: 64},
		{Key: "origin", Source: "plugin", Length: 64},
	},
	Members: Members{
		Timezone: ReportTimezone,
		Deactivate: func(ctx context.Context, effects Effects, organization, member string) error {
			return effects.RevokeTokens(ctx, organization, member)
		},
	},
}
