package api

import (
	"net/http"
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mspbots/tandem/apps/api/internal/domain"
	"github.com/mspbots/tandem/apps/api/internal/models"
)

var descriptions = map[string]string{
	"200": "OK",
	"201": "Created",
	"204": "No content",
	"302": "Redirect",
	"400": "Invalid request",
	"401": "Not signed in, session expired or account deactivated",
	"403": "The caller lacks the permission on the target (forbidden)",
	"404": "Not found",
	"409": "Conflict",
	"410": "Gone",
	"413": "Request body too large",
	"429": "Too many requests",
	"500": "Internal error",
	"503": "A dependency is unavailable",
}

var schemeDescriptions = map[string]map[string]string{
	"session": {
		"401": "Not signed in, the session expired, or the member or organization is deactivated (unauthenticated); with an API key: missing, invalid, revoked or expired, or its organization or member is deactivated (invalid_key)",
		"403": "The caller lacks the permission on the target (forbidden); with an API key also a system key, or an organization key where a member is needed (forbidden)",
	},
	"key": {
		"401": "Missing, invalid, revoked or expired API key, or its organization or member is deactivated (invalid_key)",
		"403": "The key lacks the permission (WWW-Authenticate names it as insufficient_scope), has the wrong level or belongs to another organization (forbidden)",
	},
	"token": {
		"401": "Missing, invalid or revoked personal token, or its organization or member is deactivated (invalid_token)",
	},
}

var operationDescriptions = map[string]map[string]string{
	"get-config": {
		"401": "Missing, invalid or revoked personal token (invalid_token), or an invalid, revoked or expired organization key (invalid_key); the organization or the member is deactivated counts as invalid",
		"403": "The organization key lacks tandem.events.write (forbidden), or the claude.ai account in X-Claude-Account-UUID is missing or not linked to an active member (unbound_account)",
	},
	"create-member-key": {
		"404": "The organization or the member is not found (not_found)",
		"409": "The member is inactive (member_inactive)",
	},
	"switch-organization": {
		"400": "The body is invalid, or the administrator did not give member (invalid_request)",
		"403": "The session is confined, the person is not an active member of the organization, or someone other than the administrator gave member (forbidden)",
		"404": "The member is not in the organization (not_found)",
		"409": "The member is inactive; only active members can be impersonated (member_inactive)",
	},
	"get-device": {
		"403": "The caller lacks the permission, or uses an API key other than a user key a system key issued (forbidden), or the administrator is impersonating the member: creating credentials and acting on the member's own rights are refused (impersonation)",
		"404": "The user code is wrong, already decided or expired (not_found)",
		"429": "5 wrong user codes in a row by the same member within 15 minutes (rate_limited)",
	},
	"decide-device": {
		"403": "The caller lacks the permission, or uses an API key other than a user key a system key issued (forbidden), or the administrator is impersonating the member: creating credentials and acting on the member's own rights are refused (impersonation)",
		"404": "The user code is wrong, already decided or expired (not_found)",
		"429": "5 wrong user codes in a row by the same member within 15 minutes (rate_limited)",
	},
	"create-authorization": {
		"400": "client_id is not tandem-plugin, redirect_uri is not a loopback address, or code_challenge_method is not S256 (invalid_request)",
		"403": "The caller lacks the permission, or uses an API key other than a user key a system key issued (forbidden), or the administrator is impersonating the member: creating credentials and acting on the member's own rights are refused (impersonation)",
	},
	"create-my-key": {
		"403": "The caller lacks the permission, or uses an API key other than a user key a system key issued (forbidden), or the administrator is impersonating the member: creating credentials and acting on the member's own rights are refused (impersonation)",
	},
	"revoke-my-key": {
		"403": "The caller lacks the permission, or uses an API key other than a user key a system key issued (forbidden), or the administrator is impersonating the member: creating credentials and acting on the member's own rights are refused (impersonation)",
	},
	"revoke-my-token": {
		"403": "The caller lacks the permission, or uses an API key other than a user key a system key issued (forbidden), or the administrator is impersonating the member: creating credentials and acting on the member's own rights are refused (impersonation)",
	},
	"withdraw-sent-share": {
		"403": "The caller lacks the permission, or uses an API key other than a user key a system key issued (forbidden), or the administrator is impersonating the member: creating credentials and acting on the member's own rights are refused (impersonation)",
	},
	"create-my-deletion-request": {
		"403": "The caller lacks the permission, or uses an API key other than a user key a system key issued (forbidden), or the administrator is impersonating the member: creating credentials and acting on the member's own rights are refused (impersonation)",
	},
	"login": {
		"404": "OIDC is not configured on this site, only the administrator signs in (not_found)",
	},
	"callback": {
		"404": "OIDC is not configured on this site, only the administrator signs in (not_found)",
	},
	"login-admin": {
		"200": "Signed in: the session cookie is set and the body is the same as GET /api/me",
		"401": "The password is wrong (invalid_password)",
		"429": "More than 10 requests per minute from this IP, or 5 failures in a row within 15 minutes (rate_limited)",
	},
	"authorize-device": {
		"400": "RFC 6749 error: invalid_client for a client_id other than tandem-plugin",
		"429": "More than 120 requests per minute from this IP (rate_limited)",
	},
	"create-token": {
		"400": "RFC 6749 and RFC 8628 error: authorization_pending until the member decides, slow_down when polling faster than the interval (add 5 seconds), access_denied when the member denies or is inactive, expired_token after 600 seconds, invalid_grant for a wrong or used device code, or for an authorization code that is wrong, used, older than 60 seconds, issued for another redirect_uri or challenge, or of an inactive member, unsupported_grant_type, invalid_client or invalid_request",
		"429": "More than 120 requests per minute from this IP (rate_limited)",
	},
	"list-system-prices": {
		"503": "The model prices of Langfuse are not loaded yet, or the database is unavailable (unavailable)",
	},
	"recompute-costs": {
		"503": "The model prices of Langfuse are not loaded yet, or the database is unavailable (unavailable)",
	},
	"delete-unit": {
		"409": "The unit still has members or child units (conflict)",
	},
	"import-members": {
		"400": "The CSV cannot be read or has invalid rows; preview it to see them (invalid_request)",
	},
	"send-events": {
		"400": "The batch cannot be parsed (invalid_request)",
		"401": "Missing, invalid or revoked personal token (invalid_token), or an invalid, revoked or expired organization key (invalid_key); the organization or the member is deactivated counts as invalid",
		"403": "The organization key lacks tandem.events.write (forbidden), or the claude.ai account in X-Claude-Account-UUID is missing or not linked to an active member (unbound_account)",
		"413": "More than 200 events or 1 MB (payload_too_large)",
	},
	"create-share": {
		"409": "No manager on the member record, or the manager is not an active member (no_manager)",
		"413": "The report is larger than 64 KB (payload_too_large)",
	},
	"register-member": {
		"400": "The body is invalid, the manager is not a member of the organization, the unit does not exist and the key cannot create it, or a role does not exist or cannot be bound on the organization (invalid_request)",
		"404": "The organization does not exist (not_found)",
		"409": "SCIM maintains the member, or the email belongs to another member (conflict)",
	},
	"update-application-member": {
		"400": "The body is invalid, the manager is not a member of the organization, the unit does not exist and the key cannot create it, or a role does not exist or cannot be bound on the organization (invalid_request)",
		"404": "The organization or the member does not exist (not_found)",
		"409": "SCIM maintains the member, or the email belongs to another member (conflict)",
	},
}

func init() {
	huma.DefaultArrayNullable = false
}

func register(public, signed, keyed huma.API, h *handlers) {
	huma.Register(public, huma.Operation{OperationID: "health", Method: http.MethodGet, Path: "/healthz", Summary: "Health of the database and Langfuse", Tags: []string{"health"}}, h.Health)

	auth := []string{"auth"}
	huma.Register(public, huma.Operation{OperationID: "list-methods", Method: http.MethodGet, Path: "/api/auth/methods", Summary: "Sign-in methods of the website, for the sign-in page; no session needed", Tags: auth}, h.ListMethods)
	huma.Register(public, huma.Operation{OperationID: "login", Method: http.MethodGet, Path: "/api/auth/login", Summary: "Redirect to the identity provider; failures return to /login?error=failed", Tags: auth, DefaultStatus: http.StatusFound, Errors: []int{400, 404}}, h.Login)
	huma.Register(public, huma.Operation{OperationID: "callback", Method: http.MethodGet, Path: "/api/auth/callback", Summary: "Sign-in callback of the identity provider: the verified email of the ID token enters its only organization or the organization chooser and returns to next; anyone who is not an active member of any organization goes to /pending, an ID token without a verified email to /login?error=unverified, other failures to /login?error=failed", Tags: auth, DefaultStatus: http.StatusFound, Errors: []int{404}}, h.Callback)
	huma.Register(public, huma.Operation{OperationID: "link", Method: http.MethodGet, Path: "/api/auth/link", Summary: "Redeem a one-time login link: creates a session confined to its organization and goes to /; invalid, expired or used links go to /login?error=link", Tags: auth, DefaultStatus: http.StatusFound, Errors: []int{400}}, h.Link)
	huma.Register(h.guarded(public), huma.Operation{OperationID: "login-admin", Method: http.MethodPost, Path: "/api/auth/admin", Summary: "Sign in as the administrator with ADMIN_PASSWORD; successes and failures are audited", Tags: auth, Errors: []int{400, 401, 429, 503}}, h.LoginAdmin)
	huma.Register(signed, huma.Operation{OperationID: "logout", Method: http.MethodPost, Path: "/api/auth/logout", Summary: "Sign out", Tags: auth, DefaultStatus: http.StatusNoContent, Errors: []int{401, 403}}, h.Logout)

	me := []string{"me"}
	huma.Register(signed, huma.Operation{OperationID: "get-me", Method: http.MethodGet, Path: "/api/me", Summary: "The signed-in person (admin is true for the administrator), the organizations the session can enter, the member the session acts as in the current organization (the member themselves, the member the administrator impersonates, or the member of a user key) and the permissions in effect there; key describes the API key of the request", Tags: me, Errors: []int{401, 503}}, h.GetMe)
	huma.Register(signed, huma.Operation{OperationID: "switch-organization", Method: http.MethodPut, Path: "/api/me/organization", Summary: "Enter or switch organization: a member enters one where they are active; the administrator enters any organization by impersonating one of its active members (member is required), audited as system.impersonations.start or switch; confined sessions cannot switch", Tags: me, Errors: []int{400, 401, 403, 404, 409, 503}}, h.SwitchOrganization)
	huma.Register(signed, huma.Operation{OperationID: "leave-organization", Method: http.MethodDelete, Path: "/api/me/organization", Summary: "Leave the current organization: the administrator stops impersonating, audited as system.impersonations.stop, and returns to the system area; a member returns to the organization chooser; confined sessions cannot leave", Tags: me, Errors: []int{401, 403, 503}}, h.LeaveOrganization)
	huma.Register(signed, huma.Operation{OperationID: "get-my-config", Method: http.MethodGet, Path: "/api/me/config", Summary: "Plugin settings in effect for me in the current organization, the same as GET /v1/config", Tags: me, Errors: []int{401, 403, 404, 503}}, h.GetMyConfig)

	keys := []string{"keys"}
	huma.Register(signed, annotate[models.KeysInput](huma.Operation{OperationID: "list-my-keys", Method: http.MethodGet, Path: "/api/me/keys", Summary: "My user keys in the current organization (iam.keys.write on self)", Tags: keys, Errors: []int{401, 403, 503}}), h.ListMyKeys)
	huma.Register(signed, huma.Operation{OperationID: "create-my-key", Method: http.MethodPost, Path: "/api/me/keys", Summary: "Create a user key for myself carrying permissions I have in some scope, all of them when omitted; the full key is returned only once", Tags: keys, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 503}}, h.CreateMyKey)
	huma.Register(signed, huma.Operation{OperationID: "revoke-my-key", Method: http.MethodDelete, Path: "/api/me/keys/{id}", Summary: "Revoke one of my user keys", Tags: keys, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 503}}, h.RevokeMyKey)
	huma.Register(signed, annotate[models.KeysInput](huma.Operation{OperationID: "list-iam-keys", Method: http.MethodGet, Path: "/api/iam/keys", Summary: "Organization and user keys of the current organization (iam.keys.write on the organization)", Tags: keys, Errors: []int{401, 403, 503}}), h.ListIamKeys)
	huma.Register(signed, huma.Operation{OperationID: "create-iam-key", Method: http.MethodPost, Path: "/api/iam/keys", Summary: "Create an organization key carrying the permissions of roles on the organization that keys can carry, each one I have on the organization unless only keys can carry it; the full key is returned only once", Tags: keys, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 404, 503}}, h.CreateIamKey)
	huma.Register(signed, huma.Operation{OperationID: "revoke-iam-key", Method: http.MethodDelete, Path: "/api/iam/keys/{id}", Summary: "Revoke an organization or user key of the current organization (iam.keys.write on the organization)", Tags: keys, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 503}}, h.RevokeIamKey)
	huma.Register(signed, annotate[models.KeysInput](huma.Operation{OperationID: "list-system-keys", Method: http.MethodGet, Path: "/api/system/keys", Summary: "System keys and the organization keys of every organization (administrator)", Tags: keys, Errors: []int{401, 403, 503}}), h.ListSystemKeys)
	huma.Register(signed, huma.Operation{OperationID: "create-system-key", Method: http.MethodPost, Path: "/api/system/keys", Summary: "Create a system key carrying system permissions (administrator); the full key is returned only once", Tags: keys, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 503}}, h.CreateSystemKey)
	huma.Register(signed, huma.Operation{OperationID: "revoke-system-key", Method: http.MethodDelete, Path: "/api/system/keys/{id}", Summary: "Revoke a system key or an organization key (administrator)", Tags: keys, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 503}}, h.RevokeSystemKey)
	huma.Register(signed, huma.Operation{OperationID: "get-scim", Method: http.MethodGet, Path: "/api/iam/scim", Summary: "SCIM base URL, the keys that carry iam.scim and the numbers of synced members and groups (iam.keys.write on the organization)", Tags: keys, Errors: []int{401, 403, 503}}, h.GetScim)
	huma.Register(signed, huma.Operation{OperationID: "stop-scim", Method: http.MethodDelete, Path: "/api/iam/scim", Summary: "Stop the sync: revoke the iam.scim keys and make synced members, groups and group members manual (iam.keys.write on the organization)", Tags: keys, DefaultStatus: http.StatusNoContent, Errors: []int{401, 403, 503}}, h.StopScim)

	huma.Register(signed, huma.Operation{OperationID: "get-system-overview", Method: http.MethodGet, Path: "/api/system/overview", Summary: "Platform metrics (administrator): organizations and members now, plugin holders, the consumption of the last days against the period before, each day and each model; aggregates only", Tags: []string{"platform"}, Errors: []int{400, 401, 403, 503}}, h.GetSystemOverview)

	organizations := []string{"organizations"}
	huma.Register(signed, annotate[models.OrganizationsInput](huma.Operation{OperationID: "list-system-organizations", Method: http.MethodGet, Path: "/api/system/organizations", Summary: "Every organization with its active members now, its consumption in the last days and the period before, and its latest turn (administrator)", Tags: organizations, Errors: []int{401, 403, 503}}), h.ListSystemOrganizations)
	huma.Register(signed, huma.Operation{OperationID: "create-system-organization", Method: http.MethodPost, Path: "/api/system/organizations", Summary: "Create an organization (administrator); admin names its first organization admin, created as an active member with the admin role, so the administrator can impersonate them", Tags: organizations, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 409, 503}}, h.CreateSystemOrganization)
	huma.Register(signed, annotate[models.CandidatesInput](huma.Operation{OperationID: "list-system-organization-members", Method: http.MethodGet, Path: "/api/system/organizations/{organization}/members", Summary: "Active members of an organization the administrator can impersonate, organization admins first (administrator)", Tags: organizations, Errors: []int{401, 403, 404, 503}}), h.ListSystemOrganizationMembers)
	huma.Register(signed, huma.Operation{OperationID: "update-system-organization", Method: http.MethodPatch, Path: "/api/system/organizations/{organization}", Summary: "Rename, enable or disable an organization (administrator)", Tags: organizations, Errors: []int{400, 401, 403, 404, 503}}, h.UpdateSystemOrganization)

	tokens := []string{"tokens"}
	huma.Register(h.confirming(signed), huma.Operation{OperationID: "get-device", Method: http.MethodGet, Path: "/api/me/device", Summary: "The pending device authorization of a user code: the client asking for a personal token and when (tandem.tokens.write on self)", Tags: tokens, Errors: []int{400, 401, 403, 404, 429, 503}}, h.GetDevice)
	huma.Register(h.confirming(signed), huma.Operation{OperationID: "decide-device", Method: http.MethodPost, Path: "/api/me/device", Summary: "Approve or deny the device authorization of a user code (tandem.tokens.write on self); approving issues the client a personal token of my current organization and member, audited as tandem.tokens.create", Tags: tokens, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 429, 503}}, h.DecideDevice)
	huma.Register(signed, huma.Operation{OperationID: "create-authorization", Method: http.MethodPost, Path: "/api/me/authorizations", Summary: "Issue the plugin an authorization code of RFC 6749 for my current organization and member (tandem.tokens.write on self): the sign-in page calls this after the member signs in and sends the browser to location; the code is bound to the client, the loopback redirect_uri and the S256 code challenge, works once within 60 seconds, and is stored only as a hash; audited as tandem.tokens.create", Tags: tokens, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 503}}, h.CreateAuthorization)
	huma.Register(signed, annotate[models.TokensInput](huma.Operation{OperationID: "list-my-tokens", Method: http.MethodGet, Path: "/api/me/tokens", Summary: "My personal tokens in the current organization, revoked ones included (tandem.tokens.read on self)", Tags: tokens, Errors: []int{401, 403, 503}}), h.ListMyTokens)
	huma.Register(signed, huma.Operation{OperationID: "revoke-my-token", Method: http.MethodPost, Path: "/api/me/tokens/{id}/revoke", Summary: "Revoke one of my personal tokens (tandem.tokens.revoke on self)", Tags: tokens, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 503}}, h.RevokeMyToken)
	huma.Register(signed, annotate[models.TokensInput](huma.Operation{OperationID: "list-admin-tokens", Method: http.MethodGet, Path: "/api/admin/tokens", Summary: "Personal tokens of the members tandem.tokens.read covers, revoked ones included", Tags: tokens, Errors: []int{401, 403, 503}}), h.ListAdminTokens)
	huma.Register(signed, huma.Operation{OperationID: "get-token-reporting", Method: http.MethodGet, Path: "/api/admin/tokens/reporting", Summary: "Tokens and members that uploaded turns on each of the last days, within your tandem.tokens.read", Tags: tokens, Errors: []int{400, 401, 403, 503}}, h.GetTokenReporting)
	huma.Register(signed, huma.Operation{OperationID: "revoke-admin-token", Method: http.MethodPost, Path: "/api/admin/tokens/{id}/revoke", Summary: "Revoke a personal token of a member tandem.tokens.revoke covers", Tags: tokens, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 503}}, h.RevokeAdminToken)

	shares := []string{"shares"}
	huma.Register(signed, annotate[models.SharesInput](huma.Operation{OperationID: "list-received-shares", Method: http.MethodGet, Path: "/api/me/shares", Summary: "Weekly reports shared with me as the manager in the current organization", Tags: shares, Errors: []int{401, 403, 503}}), h.ListReceivedShares)
	huma.Register(signed, huma.Operation{OperationID: "get-received-share", Method: http.MethodGet, Path: "/api/me/shares/{id}", Summary: "Open a weekly report shared with me and mark it read", Tags: shares, Errors: []int{400, 401, 403, 404, 503}}, h.GetReceivedShare)
	huma.Register(signed, annotate[models.SharesInput](huma.Operation{OperationID: "list-sent-shares", Method: http.MethodGet, Path: "/api/me/sent-shares", Summary: "Weekly reports I shared in the current organization (tandem.shares.write on self)", Tags: shares, Errors: []int{401, 403, 503}}), h.ListSentShares)
	huma.Register(signed, huma.Operation{OperationID: "withdraw-sent-share", Method: http.MethodDelete, Path: "/api/me/sent-shares/{id}", Summary: "Withdraw a weekly report I shared; it is deleted (tandem.shares.write on self)", Tags: shares, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 503}}, h.WithdrawSentShare)

	deletions := []string{"deletions"}
	huma.Register(signed, huma.Operation{OperationID: "create-my-deletion-request", Method: http.MethodPost, Path: "/api/me/deletion-request", Summary: "Ask to delete my data in the current organization (tandem.deletions.write on self); while a request is pending it is returned with 200", Tags: deletions, DefaultStatus: http.StatusCreated, Errors: []int{401, 403, 503}}, h.CreateMyDeletionRequest)
	huma.Register(signed, huma.Operation{OperationID: "get-my-deletion-request", Method: http.MethodGet, Path: "/api/me/deletion-request", Summary: "My latest deletion request in the current organization (tandem.deletions.read on self); 404 when there is none", Tags: deletions, Errors: []int{401, 403, 404, 503}}, h.GetMyDeletionRequest)
	huma.Register(signed, annotate[models.DeletionsInput](huma.Operation{OperationID: "list-admin-deletions", Method: http.MethodGet, Path: "/api/admin/deletions", Summary: "Deletion requests of the members tandem.deletions.read covers", Tags: deletions, Errors: []int{401, 403, 503}}), h.ListAdminDeletions)
	huma.Register(signed, huma.Operation{OperationID: "resolve-admin-deletion", Method: http.MethodPatch, Path: "/api/admin/deletions/{id}", Summary: "Handle a pending deletion request of a member tandem.deletions.handle covers: done deletes the data, rejected closes the request", Tags: deletions, Errors: []int{400, 401, 403, 404, 409, 503}}, h.ResolveAdminDeletion)

	huma.Register(signed, annotate[models.SilencesInput](huma.Operation{OperationID: "list-admin-silences", Method: http.MethodGet, Path: "/api/admin/silences", Summary: "Silent members tandem.silences.read covers, from the latest daily check", Tags: []string{"silences"}, Errors: []int{401, 403, 503}}), h.ListAdminSilences)

	prices := []string{"prices"}
	huma.Register(signed, annotate[models.PricesInput](huma.Operation{OperationID: "list-system-prices", Method: http.MethodGet, Path: "/api/system/prices", Summary: "Models in use with the Langfuse model whose default price tier estimates their cost, in USD per million tokens (administrator)", Tags: prices, Errors: []int{401, 403, 503}}), h.ListSystemPrices)
	huma.Register(signed, huma.Operation{OperationID: "recompute-costs", Method: http.MethodPost, Path: "/api/system/prices/recompute", Summary: "Recompute the estimated costs of all organizations for turns started in a period, with the current Langfuse prices (administrator)", Tags: prices, Errors: []int{400, 401, 403, 503}}, h.RecomputeCosts)

	exclusions := []string{"exclusions"}
	huma.Register(signed, annotate[models.ExclusionsInput](huma.Operation{OperationID: "list-system-exclusions", Method: http.MethodGet, Path: "/api/system/exclusions", Summary: "Upload exclusions (administrator): the plugin does not upload sessions they match, and the statistics and Langfuse do not store them", Tags: exclusions, Errors: []int{401, 403, 503}}), h.ListSystemExclusions)
	huma.Register(signed, huma.Operation{OperationID: "create-system-exclusion", Method: http.MethodPost, Path: "/api/system/exclusions", Summary: "Add an upload exclusion for one organization or every organization (administrator); it applies to data reported from now on, audited as system.exclusions.create", Tags: exclusions, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 404, 503}}, h.CreateSystemExclusion)
	huma.Register(signed, huma.Operation{OperationID: "delete-system-exclusion", Method: http.MethodDelete, Path: "/api/system/exclusions/{id}", Summary: "Remove an upload exclusion (administrator), audited as system.exclusions.delete", Tags: exclusions, DefaultStatus: http.StatusNoContent, Errors: []int{401, 403, 404, 503}}, h.DeleteSystemExclusion)

	conversations := []string{"conversations"}
	huma.Register(signed, annotate[models.ReviewablesInput](huma.Operation{OperationID: "list-conversation-members", Method: http.MethodGet, Path: "/api/admin/conversations/members", Summary: "Members whose conversations I can read: those tandem.conversations.read covers, and those with turns on the projects it covers", Tags: conversations, Errors: []int{401, 403, 503}}), h.ListConversationMembers)
	huma.Register(signed, annotate[models.ConversationsInput](huma.Operation{OperationID: "list-conversations", Method: http.MethodGet, Path: "/api/admin/conversations", Summary: "Sessions with turns in the last days that tandem.conversations.read covers, from the sessions and turns of Tandem: member, projects, folder, time, turns, tokens, cost and whether the conversation was uploaded; listing is not audited", Tags: conversations, Errors: []int{400, 401, 403, 404, 503}}), h.ListConversations)
	huma.Register(signed, huma.Operation{OperationID: "get-conversation", Method: http.MethodGet, Path: "/api/admin/conversations/{session}", Summary: "The turns of a session I can read, from Langfuse: messages, tool calls with their input and output, tokens and times; every view is audited as tandem.conversations.read", Tags: conversations, Errors: []int{401, 403, 404, 503}}, h.GetConversation)
	huma.Register(signed, huma.Operation{OperationID: "get-thinking", Method: http.MethodGet, Path: "/api/admin/conversations/{session}/turns/{turn}/thinking", Summary: "Thinking of the main agent in one turn, audited (tandem.conversations.read on the turn)", Tags: conversations, Errors: []int{400, 401, 403, 404, 503}}, h.GetThinking)
	huma.Register(signed, huma.Operation{OperationID: "delete-session", Method: http.MethodDelete, Path: "/api/admin/sessions/{session}", Summary: "Delete a session of the organization: its conversation in Langfuse, then its turns, usage, tools and session events in Tandem (tandem.sessions.delete, held by organization admins and by system administrators while they impersonate a member); audited as tandem.sessions.delete", Tags: conversations, DefaultStatus: http.StatusNoContent, Errors: []int{401, 403, 404, 503}}, h.DeleteSession)

	reports := []string{"reports"}
	huma.Register(signed, huma.Operation{OperationID: "get-my-report", Method: http.MethodGet, Path: "/api/me/report", Summary: "My report in the current organization, counted in my time zone (tandem.reports.read on self)", Tags: reports, Errors: []int{400, 401, 403, 404, 503}}, h.GetMyReport)
	huma.Register(signed, annotate[models.SessionsInput](huma.Operation{OperationID: "list-my-sessions", Method: http.MethodGet, Path: "/api/me/sessions", Summary: "My sessions in the range grouped by day, 50 session days per page", Tags: reports, Errors: []int{400, 401, 403, 404, 503}}), h.ListMySessions)
	huma.Register(signed, huma.Operation{OperationID: "list-report-scopes", Method: http.MethodGet, Path: "/api/org/scopes", Summary: "Scopes I can choose for the management reports, and every project for the project filter (tandem.reports.read beyond self)", Tags: reports, Errors: []int{401, 403, 503}}, h.ListReportScopes)
	huma.Register(signed, huma.Operation{OperationID: "get-org-overview", Method: http.MethodGet, Path: "/api/org/overview", Summary: "Adoption, usage and cost of a scope in the range with the 12-week trend, in its report_timezone (tandem.reports.read on the scope)", Tags: reports, Errors: []int{400, 401, 403, 404, 503}}, h.GetOrgOverview)
	huma.Register(signed, annotate[models.ActivitiesInput](huma.Operation{OperationID: "list-org-members", Method: http.MethodGet, Path: "/api/org/members", Summary: "Usage of each member of a scope in the range, with the plugin status (tandem.reports.read on the scope)", Tags: reports, Errors: []int{400, 401, 403, 404, 503}}), h.ListOrgMembers)
	huma.Register(signed, annotate[models.BreakdownInput](huma.Operation{OperationID: "list-org-units", Method: http.MethodGet, Path: "/api/org/units", Summary: "Figures of a scope by unit in the range (tandem.reports.read on the scope)", Tags: reports, Errors: []int{400, 401, 403, 404, 503}}), h.ListOrgUnits)
	huma.Register(signed, annotate[models.ProjectsReportInput](huma.Operation{OperationID: "list-org-projects", Method: http.MethodGet, Path: "/api/org/projects", Summary: "Turns of a scope by attributed project in the range, with budgets and this month's spending (tandem.reports.read on the scope)", Tags: reports, Errors: []int{400, 401, 403, 404, 503}}), h.ListOrgProjects)
	huma.Register(signed, annotate[models.LabelsInput](huma.Operation{OperationID: "list-org-labels", Method: http.MethodGet, Path: "/api/org/labels", Summary: "Turns of a scope by label in the range: each turn counts under its first label that rules can use, in the order of the registry (tandem.reports.read on the scope)", Tags: reports, Errors: []int{400, 401, 403, 404, 503}}), h.ListOrgLabels)
	huma.Register(signed, annotate[models.ListInput](huma.Operation{OperationID: "get-org-list", Method: http.MethodGet, Path: "/api/org/lists", Summary: "Heavy users, low users or idle seats of a scope this week, with the size of each list (tandem.reports.read on the scope)", Tags: reports, Errors: []int{400, 401, 403, 404, 503}}), h.GetOrgList)
	huma.Register(signed, huma.Operation{OperationID: "get-org-member-report", Method: http.MethodGet, Path: "/api/org/members/{member}/report", Summary: "The report of a member of a scope, counting only the scope's turns (tandem.reports.read on the scope)", Tags: reports, Errors: []int{400, 401, 403, 404, 503}}, h.GetOrgMemberReport)
	huma.Register(signed, annotate[models.MemberSessionsInput](huma.Operation{OperationID: "list-org-member-sessions", Method: http.MethodGet, Path: "/api/org/members/{member}/sessions", Summary: "The sessions of a member of a scope, counting only the scope's turns (tandem.reports.read on the scope)", Tags: reports, Errors: []int{400, 401, 403, 404, 503}}), h.ListOrgMemberSessions)

	huma.Register(signed, huma.Operation{OperationID: "get-registry", Method: http.MethodGet, Path: "/api/iam/registry", Summary: "The registry: permissions with the scopes they can be bound on and the principals they can be bound to, predefined roles, scope types, settings and labels; readable by any signed-in session, also the administrator outside organizations", Tags: []string{"registry"}, Errors: []int{401}}, h.GetRegistry)
	huma.Register(signed, huma.Operation{OperationID: "list-units", Method: http.MethodGet, Path: "/api/iam/units", Summary: "Units iam.units.read covers, in tree order", Tags: []string{"units"}, Errors: []int{401, 403, 503}}, h.ListUnits)
	huma.Register(signed, huma.Operation{OperationID: "create-unit", Method: http.MethodPost, Path: "/api/iam/units", Summary: "Create a unit (iam.units.write on the parent, or on the organization for a top-level unit)", Tags: []string{"units"}, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 404, 409, 503}}, h.CreateUnit)
	huma.Register(signed, huma.Operation{OperationID: "update-unit", Method: http.MethodPatch, Path: "/api/iam/units/{unit}", Summary: "Rename, change the slug or the kind of a unit, or move it with its subtree (iam.units.write on the unit and on the new parent)", Tags: []string{"units"}, Errors: []int{400, 401, 403, 404, 409, 503}}, h.UpdateUnit)
	huma.Register(signed, huma.Operation{OperationID: "delete-unit", Method: http.MethodDelete, Path: "/api/iam/units/{unit}", Summary: "Delete a unit without members or child units (iam.units.write); its bindings and settings go with it, its projects move to the organization", Tags: []string{"units"}, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 409, 503}}, h.DeleteUnit)
	huma.Register(signed, annotate[models.MembersInput](huma.Operation{OperationID: "list-members", Method: http.MethodGet, Path: "/api/iam/members", Summary: "Members iam.members.read covers", Tags: []string{"members"}, Errors: []int{400, 401, 403, 404, 503}}), h.ListMembers)
	huma.Register(signed, huma.Operation{OperationID: "create-member", Method: http.MethodPost, Path: "/api/iam/members", Summary: "Create a member into a unit iam.members.write covers; the email must be new to the organization", Tags: []string{"members"}, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 409, 503}}, h.CreateMember)
	huma.Register(signed, huma.Operation{OperationID: "update-member", Method: http.MethodPut, Path: "/api/iam/members/{member}", Summary: "Edit a member iam.members.write covers, into a unit it covers; deactivating revokes the member's tokens", Tags: []string{"members"}, Errors: []int{400, 401, 403, 404, 409, 503}}, h.UpdateMember)
	huma.Register(signed, huma.Operation{OperationID: "preview-member-import", Method: http.MethodPost, Path: "/api/iam/members/import/preview", Summary: "What importing a CSV would change, without changing anything (iam.members.write)", Tags: []string{"members"}, MaxBodyBytes: limit, Errors: []int{400, 401, 403, 503}}, h.PreviewMemberImport)
	huma.Register(signed, huma.Operation{OperationID: "import-members", Method: http.MethodPost, Path: "/api/iam/members/import", Summary: "Import a CSV in one transaction, audited; returns what changed (iam.members.write)", Tags: []string{"members"}, MaxBodyBytes: limit, Errors: []int{400, 401, 403, 503}}, h.ImportMembers)
	huma.Register(signed, annotate[models.GroupsInput](huma.Operation{OperationID: "list-groups", Method: http.MethodGet, Path: "/api/iam/groups", Summary: "Groups with their members (iam.groups.read)", Tags: []string{"groups"}, Errors: []int{401, 403, 503}}), h.ListGroups)
	huma.Register(signed, annotate[models.GroupMembersInput](huma.Operation{OperationID: "list-group-members", Method: http.MethodGet, Path: "/api/iam/groups/{group}/members", Summary: "Members of a group (iam.groups.read)", Tags: []string{"groups"}, Errors: []int{400, 401, 403, 404, 503}}), h.ListGroupMembers)
	huma.Register(signed, huma.Operation{OperationID: "create-group", Method: http.MethodPost, Path: "/api/iam/groups", Summary: "Create a manual group (iam.groups.write)", Tags: []string{"groups"}, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 409, 503}}, h.CreateGroup)
	huma.Register(signed, huma.Operation{OperationID: "rename-group", Method: http.MethodPatch, Path: "/api/iam/groups/{group}", Summary: "Rename a manual group (iam.groups.write)", Tags: []string{"groups"}, Errors: []int{400, 401, 403, 404, 409, 503}}, h.RenameGroup)
	huma.Register(signed, huma.Operation{OperationID: "delete-group", Method: http.MethodDelete, Path: "/api/iam/groups/{group}", Summary: "Delete a manual group with its members and bindings (iam.groups.write)", Tags: []string{"groups"}, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 409, 503}}, h.DeleteGroup)
	huma.Register(signed, huma.Operation{OperationID: "add-group-member", Method: http.MethodPut, Path: "/api/iam/groups/{group}/members/{member}", Summary: "Add a member to a group by hand (iam.groups.write, and being able to create every binding of the group)", Tags: []string{"groups"}, Errors: []int{400, 401, 403, 404, 503}}, h.AddGroupMember)
	huma.Register(signed, huma.Operation{OperationID: "remove-group-member", Method: http.MethodDelete, Path: "/api/iam/groups/{group}/members/{member}", Summary: "Remove a manual member from a group (iam.groups.write, and being able to revoke every binding of the group)", Tags: []string{"groups"}, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 409, 503}}, h.RemoveGroupMember)
	huma.Register(signed, annotate[models.ProjectsInput](huma.Operation{OperationID: "list-projects", Method: http.MethodGet, Path: "/api/iam/projects", Summary: "Projects iam.projects.read covers, with their rules and this month's spending", Tags: []string{"projects"}, Errors: []int{400, 401, 403, 404, 503}}), h.ListProjects)
	huma.Register(signed, huma.Operation{OperationID: "create-project", Method: http.MethodPost, Path: "/api/iam/projects", Summary: "Create a project (iam.projects.write on its unit, or on the organization); queues a reattribution", Tags: []string{"projects"}, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 404, 409, 503}}, h.CreateProject)
	huma.Register(signed, huma.Operation{OperationID: "update-project", Method: http.MethodPatch, Path: "/api/iam/projects/{project}", Summary: "Change, archive or restore a project (iam.projects.write on it, and on a new unit); archiving and restoring queue a reattribution", Tags: []string{"projects"}, Errors: []int{400, 401, 403, 404, 503}}, h.UpdateProject)
	huma.Register(signed, huma.Operation{OperationID: "save-project-rules", Method: http.MethodPut, Path: "/api/iam/projects/{project}/rules", Summary: "Replace the attribution rules of a project (iam.projects.write); queues a reattribution", Tags: []string{"projects"}, Errors: []int{400, 401, 403, 404, 503}}, h.SaveProjectRules)
	huma.Register(signed, annotate[models.RolesInput](huma.Operation{OperationID: "list-roles", Method: http.MethodGet, Path: "/api/iam/roles", Summary: "Predefined and custom roles with the number of bindings that use them (iam.roles.read)", Tags: []string{"roles"}, Errors: []int{401, 403, 503}}), h.ListRoles)
	huma.Register(signed, huma.Operation{OperationID: "create-role", Method: http.MethodPost, Path: "/api/iam/roles", Summary: "Create a custom role (iam.roles.write)", Tags: []string{"roles"}, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 409, 503}}, h.CreateRole)
	huma.Register(signed, huma.Operation{OperationID: "update-role", Method: http.MethodPatch, Path: "/api/iam/roles/{role}", Summary: "Change a custom role; its bindings follow at once (iam.roles.write)", Tags: []string{"roles"}, Errors: []int{400, 401, 403, 404, 409, 503}}, h.UpdateRole)
	huma.Register(signed, huma.Operation{OperationID: "delete-role", Method: http.MethodDelete, Path: "/api/iam/roles/{role}", Summary: "Delete a custom role no binding uses (iam.roles.write)", Tags: []string{"roles"}, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 409, 503}}, h.DeleteRole)
	huma.Register(signed, annotate[models.BindingsInput](huma.Operation{OperationID: "list-bindings", Method: http.MethodGet, Path: "/api/iam/bindings", Summary: "Bindings on the nodes iam.bindings.read covers; with node, each marked own, inherited or descendant", Tags: []string{"bindings"}, Errors: []int{400, 401, 403, 404, 503}}), h.ListBindings)
	huma.Register(signed, huma.Operation{OperationID: "create-binding", Method: http.MethodPost, Path: "/api/iam/bindings", Summary: "Bind a role to a user or group on a scope (iam.bindings.write on the scope, relative scopes count as the organization; every permission in effect must be yours there unless you write bindings on the organization)", Tags: []string{"bindings"}, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 404, 409, 503}}, h.CreateBinding)
	huma.Register(signed, huma.Operation{OperationID: "delete-binding", Method: http.MethodDelete, Path: "/api/iam/bindings/{id}", Summary: "Remove a binding, under the same limits as creating it", Tags: []string{"bindings"}, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 503}}, h.DeleteBinding)
	huma.Register(signed, annotate[models.PrincipalsInput](huma.Operation{OperationID: "list-principals", Method: http.MethodGet, Path: "/api/iam/principals", Summary: "Search active members and groups for a new binding, at most 20 (iam.bindings.write)", Tags: []string{"bindings"}, Errors: []int{400, 401, 403, 503}}), h.ListPrincipals)
	huma.Register(signed, huma.Operation{OperationID: "list-settings", Method: http.MethodGet, Path: "/api/iam/settings", Summary: "Settings that can be set on a node, with the value in effect and where it is set (iam.settings.read on the node)", Tags: []string{"settings"}, Errors: []int{400, 401, 403, 404, 503}}, h.ListSettings)
	huma.Register(signed, huma.Operation{OperationID: "set-setting", Method: http.MethodPut, Path: "/api/iam/settings/{key}", Summary: "Set a setting on a node (iam.settings.write on the node)", Tags: []string{"settings"}, Errors: []int{400, 401, 403, 404, 503}}, h.SetSetting)
	huma.Register(signed, huma.Operation{OperationID: "reset-setting", Method: http.MethodDelete, Path: "/api/iam/settings/{key}", Summary: "Remove a setting from a node so it inherits again (iam.settings.write on the node)", Tags: []string{"settings"}, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 503}}, h.ResetSetting)
	huma.Register(signed, annotate[models.AuditInput](huma.Operation{OperationID: "list-audits", Method: http.MethodGet, Path: "/api/iam/audits", Summary: "Audit entries of the current organization (iam.audits.read), including what the administrator did while impersonating a member: actor admin, the member in details.member", Tags: []string{"audits"}, Errors: []int{400, 401, 403, 503}}), h.ListAudits)
	huma.Register(signed, huma.Operation{OperationID: "get-audit-summary", Method: http.MethodGet, Path: "/api/iam/audits/summary", Summary: "Audit statistics of the current organization for the last days (iam.audits.read): entries, entries today, impersonations, entries by action and by day", Tags: []string{"audits"}, Errors: []int{400, 401, 403, 503}}, h.GetAuditSummary)
	huma.Register(signed, huma.Operation{OperationID: "get-system-audit-summary", Method: http.MethodGet, Path: "/api/system/audits/summary", Summary: "Statistics of the system records for the last days (administrator): entries, entries today, impersonations, entries by action and by day", Tags: []string{"audits"}, Errors: []int{400, 401, 403, 503}}, h.GetSystemAuditSummary)
	huma.Register(signed, annotate[models.SystemAuditInput](huma.Operation{OperationID: "list-system-audits", Method: http.MethodGet, Path: "/api/system/audits", Summary: "System records (administrator): every system.* action, such as administrator sign-ins, impersonations, organizations, system keys, prices and tasks, and everything the administrator did while impersonating", Tags: []string{"audits"}, Errors: []int{400, 401, 403, 503}}), h.ListSystemAudits)

	plugin := []string{"plugin"}
	huma.Register(h.polling(public), huma.Operation{OperationID: "authorize-device", Method: http.MethodPost, Path: "/v1/device", Summary: "Start the device authorization of RFC 8628 for the client tandem-plugin: a device code to poll with, a user code for the member to approve at the verification page, valid for 600 seconds, polled every 5 seconds", Tags: plugin, Errors: []int{400, 429, 503}}, h.Authorize)
	huma.Register(h.polling(public), huma.Operation{OperationID: "create-token", Method: http.MethodPost, Path: "/v1/token", Summary: "Get the personal token of the plugin, returned once with the member's email: poll a device code of RFC 8628 (grant_type urn:ietf:params:oauth:grant-type:device_code) until the member approves, or redeem an authorization code with its PKCE code_verifier of RFC 7636 (grant_type authorization_code)", Tags: plugin, Errors: []int{400, 429, 503}}, h.Token)
	huma.Register(h.delegated(public, configQuota), huma.Operation{OperationID: "get-config", Method: http.MethodGet, Path: "/v1/config", Summary: "Plugin settings in effect for the member, from their unit up to the organization: the member of the personal token, or with an organization key holding tandem.events.write the member whose token linked the claude.ai account in X-Claude-Account-UUID; 10 requests per token per minute", Tags: plugin, Errors: []int{401, 403, 429, 503}}, h.GetConfig)
	huma.Register(h.delegated(public, uploadQuota), huma.Operation{OperationID: "send-events", Method: http.MethodPost, Path: "/v1/events", Summary: "Store turn and session events of the member, deduplicated by event_id and attributed to projects by their labels: the member of the personal token, or with an organization key holding tandem.events.write the member whose token linked the claude.ai account in X-Claude-Account-UUID, the runtime label then set to cloud; 60 requests per token per minute", Tags: plugin, MaxBodyBytes: 1 << 20, SkipValidateBody: true, Errors: []int{400, 401, 403, 413, 429, 503}}, h.SendEvents)
	huma.Register(h.tokened(public, uploadQuota), huma.Operation{OperationID: "create-share", Method: http.MethodPost, Path: "/v1/shares", Summary: "Share a weekly report with the manager on the member record; sharing the same week again replaces it; 60 requests per token per minute", Tags: plugin, MaxBodyBytes: 256 << 10, Errors: []int{400, 401, 409, 413, 429, 503}}, h.CreateShare)

	applications := []string{"applications"}
	needs := func(permissions ...string) []map[string][]string {
		if permissions == nil {
			permissions = []string{}
		}
		return []map[string][]string{{"key": permissions}}
	}
	huma.Register(keyed, huma.Operation{OperationID: "get-caller", Method: http.MethodGet, Path: "/v1/me", Summary: "Level, organization, member, permissions and expiry of the calling key", Tags: applications, Security: needs(), Errors: []int{401, 429, 503}}, h.GetCaller)
	huma.Register(keyed, huma.Operation{OperationID: "register-organization", Method: http.MethodPost, Path: "/v1/organizations", Summary: "Register an organization by external_id (system key): a new external_id creates it (201), a known one renames it (200); whether it is enabled does not change", Tags: applications, Security: needs(domain.Organizations), DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 429, 503}}, h.RegisterOrganization)
	huma.Register(keyed, huma.Operation{OperationID: "update-organization", Method: http.MethodPatch, Path: "/v1/organizations/{organization}", Summary: "Rename, enable or disable an organization (system key); only the given fields change", Tags: applications, Security: needs(domain.Organizations), Errors: []int{400, 401, 403, 404, 429, 503}}, h.UpdateOrganization)
	huma.Register(keyed, huma.Operation{OperationID: "delete-organization", Method: http.MethodDelete, Path: "/v1/organizations/{organization}", Summary: "Delete the data of an organization (system key): its conversations in Langfuse, usage, sessions, members, units, groups, projects, roles, bindings, settings, tokens and keys; the organization stays disabled without external_id for its audit entries, audited as system.organizations.delete", Tags: applications, Security: needs(domain.Erasure), DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 429, 503}}, h.DeleteOrganization)
	huma.Register(keyed, huma.Operation{OperationID: "create-organization-key", Method: http.MethodPost, Path: "/v1/organizations/{organization}/keys", Summary: "Create an organization key (system key) carrying the permissions of roles on the organization that keys can carry; tandem.conversations.read only when the system key holds system.conversations.read; the full key is returned only once", Tags: applications, Security: needs(domain.Keys), DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 404, 429, 503}}, h.CreateOrganizationKey)
	writers := []map[string][]string{{"key": {domain.SystemMembersWrite}}, {"key": {domain.MembersWrite}}}
	huma.Register(keyed, annotate[models.ApplicationMembersInput](huma.Operation{OperationID: "list-application-members", Method: http.MethodGet, Path: "/v1/organizations/{organization}/members", Summary: "Members of an organization with their direct bindings, filtered by external_id, email, status or source (system key, or a key of the organization)", Tags: applications, Security: []map[string][]string{{"key": {domain.SystemMembersRead}}, {"key": {domain.MembersRead}}}, Errors: []int{400, 401, 403, 404, 429, 503}}), h.ListApplicationMembers)
	huma.Register(keyed, huma.Operation{OperationID: "register-member", Method: http.MethodPost, Path: "/v1/organizations/{organization}/members", Summary: "Register a member by external_id (system key, or a key of the organization): a known external_id updates the member (200); otherwise a member with the email and no external_id is linked (200), or a new active member is created (201). Only the given fields change; a missing unit is created when the key holds iam.units.write; roles replace the member's external bindings on the organization, which a key of the organization does with iam.bindings.write", Tags: applications, Security: writers, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 404, 409, 429, 503}}, h.RegisterMember)
	huma.Register(keyed, huma.Operation{OperationID: "update-application-member", Method: http.MethodPatch, Path: "/v1/organizations/{organization}/members/{member}", Summary: "Update a member (system key, or a key of the organization) with the fields of the registration; only the given fields change; a missing unit is created when the key holds iam.units.write; inactive revokes the member's plugin tokens and keys; roles replace the member's external bindings on the organization, which a key of the organization does with iam.bindings.write", Tags: applications, Security: writers, Errors: []int{400, 401, 403, 404, 409, 429, 503}}, h.UpdateApplicationMember)
	huma.Register(keyed, huma.Operation{OperationID: "create-link", Method: http.MethodPost, Path: "/v1/organizations/{organization}/members/{member}/links", Summary: "Create a one-time login link for an active member (organization key)", Tags: applications, Security: needs(domain.LinksWrite), DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 404, 429, 503}}, h.CreateLink)
	huma.Register(keyed, huma.Operation{OperationID: "create-member-key", Method: http.MethodPost, Path: "/v1/organizations/{organization}/members/{member}/keys", Summary: "Create a user key for an active member: a system key in any organization, an organization key in its own and within its permissions; the permissions are a subset of what the member holds now, all of them when omitted; tandem.conversations.read only when a system key holding system.conversations.read issues it", Tags: applications, Security: []map[string][]string{{"key": {domain.Keys}}, {"key": {domain.KeysWrite}}}, DefaultStatus: http.StatusCreated, Errors: []int{400, 401, 403, 404, 409, 429, 503}}, h.CreateMemberKey)
	huma.Register(keyed, huma.Operation{OperationID: "get-key-report", Method: http.MethodGet, Path: "/v1/me/report", Summary: "The report of the key's member, the same as GET /api/me/report (user key)", Tags: applications, Security: needs(domain.ReportsRead), Errors: []int{400, 401, 403, 404, 429, 503}}, h.GetKeyReport)
	huma.Register(keyed, huma.Operation{OperationID: "revoke-key", Method: http.MethodDelete, Path: "/v1/keys/{id}", Summary: "Revoke a key: a system key with system.keys.write may revoke any organization or user key, an organization key with iam.keys.write any user key of its organization", Tags: applications, Security: []map[string][]string{{"key": {domain.Keys}}, {"key": {domain.KeysWrite}}}, DefaultStatus: http.StatusNoContent, Errors: []int{400, 401, 403, 404, 429, 503}}, h.RevokeKey)

	document := public.OpenAPI()
	refusal := document.Components.Schemas.Schema(reflect.TypeFor[models.Refusal](), true, "")
	for _, path := range []string{"/v1/device", "/v1/token"} {
		document.Paths[path].Post.Responses["400"] = &huma.Response{Content: map[string]*huma.MediaType{"application/json": {Schema: refusal}}}
	}
	health := document.Paths["/healthz"].Get
	health.Responses["503"] = &huma.Response{Content: health.Responses["200"].Content}
	for _, op := range []*huma.Operation{
		document.Paths["/v1/organizations"].Post,
		document.Paths["/v1/organizations/{organization}/members"].Post,
		document.Paths["/api/me/deletion-request"].Post,
	} {
		op.Responses["200"] = &huma.Response{Content: op.Responses["201"].Content}
	}
	describe(document)
}

func describe(document *huma.OpenAPI) {
	for _, item := range document.Paths {
		for _, op := range []*huma.Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete} {
			if op == nil {
				continue
			}
			delete(op.Responses, "422")
			delete(op.Responses, "default")
			overrides := []map[string]string{descriptions}
			if len(op.Security) > 0 {
				for scheme := range op.Security[0] {
					overrides = append(overrides, schemeDescriptions[scheme])
				}
			}
			overrides = append(overrides, operationDescriptions[op.OperationID])
			for status, response := range op.Responses {
				for _, texts := range overrides {
					if text, ok := texts[status]; ok {
						response.Description = text
					}
				}
			}
		}
	}
}
