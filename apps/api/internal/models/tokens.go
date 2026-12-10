package models

import "time"

type Token struct {
	ID          string     `json:"id" format:"uuid" doc:"Token ID"`
	Member      string     `json:"member" format:"uuid" doc:"Member ID the token belongs to"`
	Email       string     `json:"email" doc:"Email of the member"`
	Name        string     `json:"name" doc:"Name of the member"`
	Unit        *string    `json:"unit" nullable:"true" doc:"Slug path of the member's unit, null when unassigned"`
	Hint        string     `json:"hint" doc:"Last 4 characters of the token"`
	Created     time.Time  `json:"created_at" doc:"Creation time"`
	Seen        *time.Time `json:"seen_at" nullable:"true" doc:"Last request of the plugin, null when the token was never used"`
	IP          *string    `json:"ip" nullable:"true" doc:"IP address of the last request"`
	Plugin      *string    `json:"plugin_version" nullable:"true" doc:"Plugin version reported by the last request"`
	Client      *string    `json:"client_version" nullable:"true" doc:"Claude Code version reported by the last request"`
	AccountUUID *string    `json:"account_uuid" nullable:"true" format:"uuid" doc:"UUID of the claude.ai account the plugin last reported with this token; events that the plugin sends from claude.ai with the organization key and this account count for the member, null when none was reported"`
	Revoked     *time.Time `json:"revoked_at" nullable:"true" doc:"Revocation time, null while the token is valid"`
}

type TokenPath struct {
	ID string `path:"id" format:"uuid" doc:"Token ID"`
}

type Reporting struct {
	Timezone string         `json:"timezone" doc:"Time zone of the days: the report_timezone of the organization"`
	Range    Span           `json:"range" doc:"Days of the range"`
	Days     []ReportingDay `json:"days" doc:"Each day of the range, oldest first"`
}

type ReportingDay struct {
	Date   string `json:"date" format:"date" doc:"Day"`
	Tokens int64  `json:"tokens" doc:"Tokens that uploaded at least 1 turn that day"`
	Users  int64  `json:"users" doc:"Members whose tokens uploaded at least 1 turn that day"`
}

type TokensInput struct {
	Window
	Sort     string    `query:"sort" enum:"name,-name,email,-email,unit,-unit,created_at,-created_at,seen_at,-seen_at,plugin_version,-plugin_version,client_version,-client_version" default:"name" doc:"Field to sort by, - in front for descending; the ID breaks ties"`
	Q        string    `query:"q" maxLength:"200" search:"name,email,hint,ip,account_uuid" doc:"Case-insensitive search in name, email, hint, ip, account_uuid"`
	Unit     []string  `query:"unit" doc:"Slug paths: only tokens of members of these units and the units below them"`
	State    []string  `query:"state" enum:"active,revoked" facet:"true" doc:"active, revoked"`
	Plugin   []string  `query:"plugin_version" facet:"true" doc:"Plugin versions"`
	Client   []string  `query:"client_version" facet:"true" doc:"Claude Code versions"`
	SeenFrom time.Time `query:"seen_at_from" doc:"Only tokens that last reported at or after this time (ISO 8601)"`
	SeenTo   time.Time `query:"seen_at_to" doc:"Only tokens that last reported before this time (ISO 8601)"`
}
