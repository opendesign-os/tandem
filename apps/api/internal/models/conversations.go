package models

import "time"

type ConversationsInput struct {
	Window
	Days    int      `query:"days" enum:"1,7,30,90" default:"7" doc:"Sessions with turns in the last 1, 7, 30 or 90 days"`
	Sort    string   `query:"sort" enum:"started_at,-started_at,duration,-duration,turns,-turns,tokens,-tokens,cost,-cost" default:"-started_at" doc:"Field to sort by, - in front for descending; the session breaks ties"`
	Q       string   `query:"q" maxLength:"200" search:"session,name,email,folder" doc:"Case-insensitive search in session, name, email, folder"`
	Member  []string `query:"member" doc:"Member IDs: only their sessions"`
	Project []string `query:"project" facet:"true" doc:"Project slugs: only the turns attributed to these projects"`
}

type ReviewablesInput struct {
	Window
	Sort string   `query:"sort" enum:"name,-name,email,-email" default:"name" doc:"Field to sort by, - in front for descending; the email breaks ties"`
	Q    string   `query:"q" maxLength:"200" search:"name,email" doc:"Case-insensitive search in name, email"`
	Unit []string `query:"unit" doc:"Slug paths: only members of these units and the units below them"`
}

type SessionPath struct {
	Session string `path:"session" doc:"Session ID"`
}

type TurnPath struct {
	Session string `path:"session" doc:"Session ID"`
	Turn    int    `path:"turn" minimum:"1" doc:"Turn number, starting at 1"`
}

type Person struct {
	ID    string  `json:"id" format:"uuid" doc:"Member ID"`
	Email string  `json:"email" doc:"Email"`
	Name  string  `json:"name" doc:"Name"`
	Unit  *string `json:"unit" nullable:"true" doc:"Slug path of the unit, null when unassigned"`
}

type Conversation struct {
	Session  string    `json:"session" doc:"Session ID of Claude Code, the same in Langfuse"`
	Member   string    `json:"member" format:"uuid" doc:"Member ID"`
	Name     string    `json:"name" doc:"Name of the member"`
	Email    string    `json:"email" doc:"Email of the member"`
	Folder   *string   `json:"folder" nullable:"true" doc:"Folder label of the session, null when not recorded"`
	Projects []string  `json:"projects" doc:"Names of the projects the visible turns are attributed to"`
	Started  time.Time `json:"started_at" doc:"Start of the first visible turn"`
	Duration int64     `json:"duration" doc:"Seconds from the first visible turn to the end of the session, or to its last visible turn while it runs"`
	Turns    int64     `json:"turns" doc:"Visible turns"`
	Tokens   int64     `json:"tokens" doc:"Tokens of the visible turns"`
	Cost     float64   `json:"cost" doc:"Estimated cost of the visible turns in USD"`
	Content  bool      `json:"content" doc:"Whether the plugin uploaded the conversation; only then has the session a transcript"`
	Runtime  string    `json:"runtime" enum:"local,cloud" doc:"Where the session ran: local on a computer, or cloud in claude.ai, where the plugin uploads with the organization key and Tandem finds the member through the claude.ai account"`
}

type Transcript struct {
	Member  string  `json:"member" format:"uuid" doc:"Member ID"`
	Email   string  `json:"email" doc:"Email of the member"`
	Name    string  `json:"name" doc:"Name of the member"`
	Session string  `json:"session" doc:"Session ID"`
	Folder  *string `json:"folder" nullable:"true" doc:"Last folder of the working directory, null when not recorded"`
	Runtime string  `json:"runtime" enum:"local,cloud" doc:"Where the session ran: local on a computer, or cloud in claude.ai, where the plugin uploads with the organization key and Tandem finds the member through the claude.ai account"`
	Turns   []Turn  `json:"turns" doc:"Visible turns in order, empty when the conversation was not uploaded"`
}

type Turn struct {
	Number  int       `json:"turn" doc:"Turn number"`
	Started time.Time `json:"started_at" doc:"Start time"`
	Ended   time.Time `json:"ended_at" doc:"End time"`
	State   string    `json:"state" enum:"done,interrupted,failed" doc:"Done, interrupted or failed"`
	Prompt  string    `json:"prompt" doc:"Message of the member"`
	Answer  string    `json:"answer" doc:"Final message of the assistant"`
	Tokens  int64     `json:"tokens" doc:"Tokens of the model calls of the turn"`
	Calls   []Call    `json:"calls" doc:"Tool calls in time order"`
}

type Call struct {
	Tool    string    `json:"tool" doc:"Tool name"`
	Summary string    `json:"summary" doc:"Main input, truncated after 300 characters"`
	Input   string    `json:"input" doc:"Input as uploaded, JSON shown indented"`
	Output  string    `json:"output" doc:"Output as uploaded, JSON shown indented"`
	OK      bool      `json:"ok" doc:"Whether the call succeeded"`
	Started time.Time `json:"started_at" doc:"Start time"`
}
