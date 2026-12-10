package models

import (
	"encoding/json"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mspbots/tandem/apps/api/internal/domain"
)

type Batch struct {
	Events []Event `json:"events" maxItems:"200" doc:"Turn and session events, at most 200 and 1 MB per batch; an invalid event is rejected alone and the others are stored"`
}

type Delegation struct {
	AccountUUID string `header:"X-Claude-Account-UUID" doc:"UUID of the claude.ai account Claude Code runs under, CLAUDE_CODE_ACCOUNT_UUID; a value that is not a UUID counts as absent. With a personal token it links the account to the token: the first member to link an account keeps it. With an organization key holding tandem.events.write it is required and names the member through the token that linked it"`
}

type BatchRequest struct {
	Delegation
	Body    Batch
	RawBody []byte
}

type Event struct {
	json.RawMessage
}

func (Event) Schema(r huma.Registry) *huma.Schema {
	turn := r.Schema(reflect.TypeFor[TurnEvent](), true, "")
	session := r.Schema(reflect.TypeFor[SessionEvent](), true, "")
	return &huma.Schema{
		OneOf:         []*huma.Schema{turn, session},
		Discriminator: &huma.Discriminator{PropertyName: "type", Mapping: map[string]string{"turn": turn.Ref, "session": session.Ref}},
	}
}

type TurnEvent struct {
	Type        string    `json:"type" enum:"turn" doc:"Kind of the event"`
	Event       string    `json:"event_id" minLength:"1" maxLength:"120" doc:"<session_id>:<turn>"`
	Session     string    `json:"session_id" minLength:"1" maxLength:"64" doc:"Session ID of Claude Code"`
	Turn        int32     `json:"turn" minimum:"1" doc:"Number of the prompt in the session, starting at 1"`
	Started     time.Time `json:"started_at" doc:"Time of the prompt; at most 35 days old and at most 10 minutes ahead"`
	Labels      Labels    `json:"labels,omitempty" doc:"Labels of the turn; keys the registry does not declare are dropped"`
	Usage       []Usage   `json:"usage" doc:"Tokens by model, one entry per model"`
	Tools       []Tool    `json:"tools" maxItems:"500" doc:"Tool calls in order"`
	Subagents   int32     `json:"subagents,omitempty" minimum:"0" doc:"Subagents started in the turn, nested ones included"`
	Interrupted bool      `json:"interrupted,omitempty" doc:"Whether the member interrupted the turn"`
	Effort      string    `json:"effort,omitempty" enum:"low,medium,high,xhigh,max" doc:"Effort level Claude Code recorded for the turn; absent when it recorded none"`
	Model       string    `json:"model,omitempty" maxLength:"64" doc:"Model of the reply that recorded the effort; absent when there is none or it was a synthetic reply"`
}

type Usage struct {
	Model        string `json:"model" minLength:"1" maxLength:"64" doc:"Model ID"`
	Input        int64  `json:"input" minimum:"0" doc:"Input tokens"`
	Output       int64  `json:"output" minimum:"0" doc:"Output tokens"`
	CacheRead    int64  `json:"cache_read" minimum:"0" doc:"Tokens read from the cache"`
	CacheWrite5m int64  `json:"cache_write_5m" minimum:"0" doc:"Tokens written to the 5-minute cache"`
	CacheWrite1h int64  `json:"cache_write_1h" minimum:"0" doc:"Tokens written to the 1-hour cache"`
}

type Tool struct {
	Category string `json:"category" enum:"read,edit,shell,web,mcp,skill,agent,other" doc:"Category of the tool"`
	Name     string `json:"name,omitempty" maxLength:"128" doc:"Tool name, for categories other than mcp and skill"`
	Server   string `json:"server,omitempty" maxLength:"128" doc:"MCP server, for the mcp category"`
	Skill    string `json:"skill,omitempty" maxLength:"128" doc:"Skill or slash command, for the skill category"`
	OK       bool   `json:"ok" doc:"Whether the call succeeded"`
	Duration *int32 `json:"duration,omitempty" minimum:"0" doc:"Duration in milliseconds"`
}

type SessionEvent struct {
	Type    string    `json:"type" enum:"session" doc:"Kind of the event"`
	Event   string    `json:"event_id" minLength:"1" maxLength:"120" doc:"<session_id>:start:<milliseconds> or <session_id>:end:<milliseconds>"`
	Phase   string    `json:"phase" enum:"start,end" doc:"Start or end of the session"`
	Session string    `json:"session_id" minLength:"1" maxLength:"64" doc:"Session ID of Claude Code"`
	At      time.Time `json:"at" doc:"Time of the event; at most 35 days old and at most 10 minutes ahead"`
	Labels  Labels    `json:"labels,omitempty" doc:"Labels of the session; keys the registry does not declare are dropped"`
}

type Events struct {
	Turns    []TurnEvent
	Sessions []SessionEvent
}

type Receipt struct {
	Accepted   int         `json:"accepted" doc:"New events stored"`
	Duplicates int         `json:"duplicates" doc:"Events stored before, recognized by event_id"`
	Excluded   int         `json:"excluded" doc:"Events an upload exclusion matches, not stored"`
	Rejected   []Rejection `json:"rejected" doc:"Invalid events, not stored"`
}

type Rejection struct {
	Event string `json:"event_id" doc:"event_id of the rejected event, empty when it has none"`
	Error string `json:"error" doc:"invalid_field:<field>, nested fields written as usage.model" example:"invalid_field:started_at"`
}

func Reject(event, field string) Rejection {
	return Rejection{Event: event, Error: "invalid_field:" + field}
}

type Labels map[string]any

func (Labels) Schema(huma.Registry) *huma.Schema {
	properties := map[string]*huma.Schema{}
	for _, label := range domain.Catalog.Labels {
		properties[label.Key] = &huma.Schema{Type: huma.TypeString, MaxLength: new(label.Length), Description: "Reported by the " + label.Source}
	}
	return &huma.Schema{Type: huma.TypeObject, Properties: properties, AdditionalProperties: true}
}
