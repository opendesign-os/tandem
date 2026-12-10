package models

import "time"

type RangeInput struct {
	Range string `query:"range" enum:"week,previous,recent" default:"week" doc:"This week, last week or the last 4 weeks, in natural weeks starting on Monday 00:00"`
}

type SessionsInput struct {
	RangeInput
	Window
	Sort   string   `query:"sort" enum:"started_at,-started_at,turns,-turns,tokens,-tokens,cost,-cost" default:"-started_at" doc:"Field to sort by, - in front for descending; the session breaks ties"`
	Q      string   `query:"q" maxLength:"200" search:"folder,session" doc:"Case-insensitive search in folder, session"`
	Folder []string `query:"folder" facet:"true" doc:"Folders"`
}

type ActivitiesInput struct {
	ScopeRangeInput
	Window
	Sort    string   `query:"sort" enum:"name,-name,unit,-unit,active_days,-active_days,sessions,-sessions,turns,-turns,tokens,-tokens,cost,-cost,seen_at,-seen_at" default:"-turns" doc:"Field to sort by, - in front for descending; the email breaks ties"`
	Q       string   `query:"q" maxLength:"200" search:"name,email" doc:"Case-insensitive search in name, email"`
	Unit    []string `query:"unit" doc:"Slug paths: only members of these units and the units below them"`
	Account []string `query:"account" enum:"none,team,api" facet:"true" doc:"none, team, api"`
	Status  []string `query:"status" enum:"active,inactive" facet:"true" doc:"active, inactive"`
	Plugin  []string `query:"plugin" enum:"unbound,normal,silent,stale" facet:"true" doc:"unbound, normal, silent, stale"`
}

type ScopeInput struct {
	Scope string `query:"scope" maxLength:"800" doc:"organization, unit:<slug path>, project:<slug> or reports, within your tandem.reports.read; the first one you can choose when omitted"`
}

type FilterInput struct {
	Project string `query:"project" pattern:"^([a-z0-9-]{1,64})$" doc:"Only turns attributed to this project slug, or none for unattributed turns; not allowed with a project scope"`
}

type ScopeRangeInput struct {
	ScopeInput
	FilterInput
	RangeInput
}

type ProjectsReportInput struct {
	ScopeInput
	RangeInput
	Window
	Sort string   `query:"sort" enum:"name,-name,users,-users,turns,-turns,tokens,-tokens,cost,-cost,spent,-spent" doc:"Field to sort by, - in front for descending; by estimated cost with unattributed turns last when omitted"`
	Q    string   `query:"q" maxLength:"200" search:"name,slug" doc:"Case-insensitive search in the project name and slug"`
	Kind []string `query:"kind" facet:"true" doc:"Kinds of the projects"`
}

type LabelsInput struct {
	ScopeRangeInput
	Window
	Sort string   `query:"sort" enum:"users,-users,turns,-turns,tokens,-tokens,cost,-cost" default:"-cost" doc:"Field to sort by, - in front for descending; the key and value break ties"`
	Q    string   `query:"q" maxLength:"200" search:"value" doc:"Case-insensitive search in the value"`
	Key  []string `query:"key" facet:"true" doc:"Label keys; an empty key stands for turns without a label that rules can use"`
}

type MemberReportInput struct {
	MemberPath
	ScopeInput
	RangeInput
}

type MemberSessionsInput struct {
	MemberPath
	ScopeInput
	SessionsInput
}

type ListInput struct {
	ScopeInput
	Kind string `query:"kind" required:"true" enum:"heavy,low,idle" doc:"heavy: users whose turns this week put them in the top heavy_user_ratio; low: seats with fewer than low_usage_turns turns this week; idle: seats without a turn in the last 7×24 hours"`
	Window
	Sort    string   `query:"sort" enum:"name,-name,unit,-unit,active_days,-active_days,sessions,-sessions,turns,-turns,tokens,-tokens,cost,-cost,seen_at,-seen_at" default:"-turns" doc:"Field to sort by, - in front for descending; the email breaks ties"`
	Q       string   `query:"q" maxLength:"200" search:"name,email" doc:"Case-insensitive search in name, email"`
	Unit    []string `query:"unit" doc:"Slug paths: only members of these units and the units below them"`
	Account []string `query:"account" enum:"none,team,api" facet:"true" doc:"none, team, api"`
}

type Span struct {
	From    string `json:"from" format:"date" doc:"First day of the range in the time zone of the report"`
	To      string `json:"to" format:"date" doc:"Last day of the range, included"`
	Elapsed int64  `json:"elapsed" doc:"Days of the range up to today, today included"`
}

type Figure struct {
	Name     string     `json:"name" enum:"turns,active_days,sessions,tokens,cost,turns_per_session,cache_hit_rate,tool_success_rate,interruption_rate,subagents,input,output,cache_read,cache_write,users,new_users,active_rate,coverage,active_days_per_user,cost_per_user" doc:"Metric, defined in the statistics rules of the service layer"`
	Value    *float64   `json:"value" nullable:"true" doc:"Value over the range; null for a rate whose denominator is 0"`
	Previous *float64   `json:"previous" nullable:"true" doc:"Value over the period of the same length right before the range, up to the same moment; null for a rate whose denominator is 0"`
	Series   []*float64 `json:"series" doc:"Value of each week in weeks, the current week up to now; null for a rate whose denominator is 0"`
}

type Model struct {
	Model  string   `json:"model" doc:"Model ID"`
	Tokens int64    `json:"tokens" doc:"Tokens of the model in the range"`
	Cost   *float64 `json:"cost" nullable:"true" doc:"Estimated cost of the model in the range in USD; null when none of its usage in the range has a price"`
	Series []int64  `json:"series" doc:"Tokens of the model in each week in weeks"`
}

type Bucket struct {
	From  int64  `json:"from" doc:"Smallest value in the bucket"`
	To    *int64 `json:"to" nullable:"true" doc:"Largest value in the bucket, null for the last bucket"`
	Count int64  `json:"count" doc:"Sessions or members whose value falls in the bucket"`
}

type Day struct {
	Date    string   `json:"date" format:"date" doc:"Day in the time zone of the report"`
	Turns   *int64   `json:"turns" nullable:"true" doc:"Turns started that day, null for days after today"`
	Average *float64 `json:"average" nullable:"true" doc:"Turns of the 7 days ending that day divided by 7, null for days after today"`
}

type Use struct {
	Name  string `json:"name" doc:"Skill or MCP server"`
	Calls int64  `json:"calls" doc:"Calls"`
}

type Records struct {
	Current int64 `json:"current_streak" doc:"Consecutive days with turns up to today, or up to yesterday while today has none"`
	Longest int64 `json:"longest_streak" doc:"Longest run of consecutive days with turns in days"`
	Busiest *Day  `json:"busiest,omitempty" doc:"Day in days with the most turns, the earliest on a tie; absent without turns"`
	Skill   *Use  `json:"skill,omitempty" doc:"Most called skill in days, absent when none was called"`
}

type Folder struct {
	Folder *string `json:"folder" nullable:"true" doc:"Folder label of the turns, null for turns without one"`
	Turns  int64   `json:"turns" doc:"Turns in the range"`
}

type Effort struct {
	Model  *string `json:"model" nullable:"true" doc:"Model of the replies that recorded the effort, null for turns without one"`
	Effort *string `json:"effort" nullable:"true" enum:"low,medium,high,xhigh,max" doc:"Effort level of the turns, null for turns without one"`
	Turns  int64   `json:"turns" doc:"Turns in the range"`
	Tokens int64   `json:"tokens" doc:"Tokens of those turns, subagents included"`
	Cost   float64 `json:"cost" doc:"Estimated cost of those turns in USD"`
}

type Source struct {
	Runtime    string  `json:"runtime" enum:"local,cloud" doc:"Where Claude Code ran: local on a computer, cloud in claude.ai; turns without the runtime label count as local, since plugins before 0.13.0 ran only on computers"`
	Entrypoint *string `json:"entrypoint" nullable:"true" doc:"CLAUDE_CODE_ENTRYPOINT the plugin reported, such as cli, claude-desktop, claude-vscode, remote or remote_cowork; null when not reported"`
	Origin     *string `json:"origin" nullable:"true" doc:"CLAUDE_CODE_SESSION_ORIGIN the plugin reported, such as claude_ai_chat; null when not reported"`
	Turns      int64   `json:"turns" doc:"Turns in the range"`
	Users      int64   `json:"users" doc:"Members with those turns"`
	Tokens     int64   `json:"tokens" doc:"Tokens of those turns, subagents included"`
	Cost       float64 `json:"cost" doc:"Estimated cost of those turns in USD"`
}

type Category struct {
	Category string   `json:"category" enum:"read,edit,shell,web,mcp,skill,agent,other" doc:"Tool category"`
	Calls    int64    `json:"calls" doc:"Calls in the range"`
	Failures int64    `json:"failures" doc:"Failed calls; the success rate is (calls - failures) / calls"`
	Median   *float64 `json:"median" nullable:"true" doc:"Median duration in milliseconds of the calls with a duration, null when none has one"`
	P90      *float64 `json:"p90" nullable:"true" doc:"90th percentile of the same durations in milliseconds, null when none has one"`
}

type Report struct {
	Member     Person       `json:"member" doc:"The member of the report"`
	Timezone   string       `json:"timezone" doc:"Time zone of the member; days, weeks and hours are counted in it"`
	Range      Span         `json:"range" doc:"Days of the range"`
	Weeks      []string     `json:"weeks" format:"date" doc:"Mondays of the 12 weeks ending with the last week of the range, oldest first; every series follows them"`
	Figures    []Figure     `json:"figures" doc:"turns, active_days, sessions, tokens, cost, turns_per_session, cache_hit_rate, tool_success_rate, interruption_rate and subagents"`
	Tokens     []Figure     `json:"tokens" doc:"input, output, cache_read and cache_write"`
	Models     []Model      `json:"models" doc:"Models used in the weeks, by tokens in the range, then tokens in the weeks"`
	Days       []Day        `json:"days" doc:"Every day of the 52 weeks ending with this week; the range is a part of them"`
	Hours      [7][24]int64 `json:"hours" doc:"Turns in the range by weekday, Monday first, and by hour of the day"`
	Lengths    []Bucket     `json:"lengths" doc:"Sessions with turns in the range by those turns: 1, 2-3, 4-7, 8-15, 16-31, 32-63, 64 or more"`
	Categories []Category   `json:"categories" doc:"Tool calls in the range by category, most called first"`
	Records    Records      `json:"records" doc:"Personal records in days"`
	Folders    []Folder     `json:"folders" doc:"Turns by folder label in the range"`
	Efforts    []Effort     `json:"efforts" doc:"Turns in the range by the model and the effort level that the replies recorded: models by name, levels from low to max, turns without one last"`
	Sources    []Source     `json:"sources" doc:"Turns in the range by where Claude Code ran, its entrypoint and the origin of the session, most turns first"`
	Skills     []Use        `json:"skills" doc:"Skill calls in the range"`
	Connectors []Use        `json:"connectors" doc:"MCP server calls in the range"`
}

type SessionItem struct {
	Date    string    `json:"date" format:"date" doc:"Day in the time zone of the member; a session used on two days is listed on both"`
	Session string    `json:"session" doc:"Session ID"`
	Folder  *string   `json:"folder" nullable:"true" doc:"Folder label of the session, null when not recorded"`
	Runtime string    `json:"runtime" enum:"local,cloud" doc:"Where the session ran: local on a computer, or cloud in claude.ai"`
	Started time.Time `json:"started_at" doc:"Start of the session's first turn that day"`
	Turns   int64     `json:"turns" doc:"Turns of the session that day"`
	Tokens  int64     `json:"tokens" doc:"Tokens of those turns"`
	Cost    float64   `json:"cost" doc:"Estimated cost of those turns in USD"`
}

type SessionDay struct {
	Date     string `json:"date" format:"date" doc:"Day in the time zone of the member"`
	Sessions int64  `json:"sessions" doc:"Sessions with turns that day, on every page"`
	Turns    int64  `json:"turns" doc:"Turns that day, on every page"`
}

type SessionPage struct {
	Page[SessionItem]
	Days []SessionDay `json:"days" doc:"Totals of the days that appear on this page"`
}

type Scope struct {
	Scope    string  `json:"scope" doc:"Scope of the report: organization, unit:<slug path>, project:<slug> or reports"`
	Project  *string `json:"project" nullable:"true" doc:"Project filter: a project slug or none; null without a filter"`
	Timezone string  `json:"timezone" doc:"report_timezone in effect for the scope; days, weeks and hours are counted in it"`
}

type Funnel struct {
	Seats  int64 `json:"seats" doc:"Active members with a Claude account"`
	Bound  int64 `json:"bound" doc:"Seats with a valid token at the end of the range, or now while the range lasts"`
	Active int64 `json:"active" doc:"Bound seats with at least one turn in the range"`
	Heavy  int64 `json:"heavy" doc:"Active seats who are heavy users of the range"`
}

type Rank struct {
	Name     string `json:"name" doc:"Skill, MCP server or folder"`
	Count    int64  `json:"count" doc:"Calls in the range for skills and MCP servers, turns for folders"`
	Previous int64  `json:"previous" doc:"The same in the period of the same length right before the range, up to the same moment"`
	Users    int64  `json:"users" doc:"Members who used it in the range"`
}

type Overview struct {
	Scope
	Range        Span         `json:"range" doc:"Days of the range"`
	Weeks        []string     `json:"weeks" format:"date" doc:"Mondays of the 12 weeks ending with the last week of the range, oldest first; every series follows them"`
	Figures      []Figure     `json:"figures" doc:"users, new_users, active_rate, coverage, active_days_per_user, turns, tokens, cost, cost_per_user and cache_hit_rate"`
	Models       []Model      `json:"models" doc:"Models used in the weeks, by tokens in the range, then tokens in the weeks"`
	Funnel       Funnel       `json:"funnel" doc:"Adoption steps, each a part of the one before"`
	Distribution []Bucket     `json:"distribution" doc:"Seats and the members with turns in the range, by their turns in the range: 0, 1-4, 5-9, 10-19, 20-49, 50-99, 100-199, 200-499, 500 or more"`
	Hours        [7][24]int64 `json:"hours" doc:"Turns in the range by weekday, Monday first, and by hour of the day"`
	Skills       []Rank       `json:"skills" doc:"The 10 most called skills in the range"`
	Connectors   []Rank       `json:"connectors" doc:"The 10 most called MCP servers in the range"`
	Folders      []Rank       `json:"folders" doc:"The 10 folders with the most turns in the range, turns without a folder left out"`
	Efforts      []Effort     `json:"efforts" doc:"Turns in the range by the model and the effort level that the replies recorded: models by name, levels from low to max, turns without one last"`
	Sources      []Source     `json:"sources" doc:"Turns in the range by where Claude Code ran, its entrypoint and the origin of the session, most turns first"`
}

type Activity struct {
	Member     string     `json:"member" format:"uuid" doc:"Member ID"`
	Email      string     `json:"email" doc:"Email"`
	Name       string     `json:"name" doc:"Name"`
	Unit       *string    `json:"unit" nullable:"true" doc:"Slug path of the unit, null when unassigned"`
	Account    string     `json:"account" enum:"none,team,api" doc:"Claude account type"`
	Status     string     `json:"status" enum:"active,inactive" doc:"Member status; inactive members appear only with turns in the range"`
	Days       int64      `json:"active_days" doc:"Days with turns in the range"`
	Sessions   int64      `json:"sessions" doc:"Sessions with turns in the range"`
	Turns      int64      `json:"turns" doc:"Turns in the range"`
	Tokens     int64      `json:"tokens" doc:"Tokens in the range"`
	Cost       float64    `json:"cost" doc:"Estimated cost in USD"`
	Series     []*int64   `json:"series" doc:"Turns of each day of the range, null for days after today"`
	Skills     []string   `json:"skills" doc:"The 3 most called skills in the range"`
	Connectors []string   `json:"connectors" doc:"The 3 most called MCP servers in the range"`
	Seen       *time.Time `json:"seen_at" nullable:"true" doc:"Start of the member's last turn in the scope, null when none"`
	Plugin     string     `json:"plugin" enum:"unbound,normal,silent,stale" doc:"Plugin status: unbound without a valid token, silent on the silence list, normal with a report in the last 72 hours, otherwise stale"`
}

type Activities struct {
	Scope
	Range Span `json:"range" doc:"Days of the range"`
	Page[Activity]
}

type Segments struct {
	Heavy int64 `json:"heavy" doc:"Members on the heavy list"`
	Low   int64 `json:"low" doc:"Members on the low list"`
	Idle  int64 `json:"idle" doc:"Members on the idle list"`
}

type List struct {
	Activities
	Segments Segments `json:"segments" doc:"Sizes of the three lists"`
}

type Branch struct {
	Type         string   `json:"type" enum:"unit,direct,unassigned" doc:"unit: a unit with its descendants; direct: the members of the chosen unit itself; unassigned: members without a unit"`
	Unit         *string  `json:"unit" nullable:"true" doc:"Slug path of the unit, null for unassigned"`
	Name         *string  `json:"name" nullable:"true" doc:"Display name of the unit, null for unassigned"`
	Children     bool     `json:"children" doc:"Whether the unit has child units to drill into"`
	Members      int64    `json:"members" doc:"Active members"`
	Users        int64    `json:"users" doc:"Members with at least one turn in the range"`
	Seats        int64    `json:"seats" doc:"Active members with a Claude account"`
	ActiveRate   *float64 `json:"active_rate" nullable:"true" doc:"Seats with turns in the range divided by seats, null without seats"`
	Turns        int64    `json:"turns" doc:"Turns in the range"`
	TurnsPerUser *float64 `json:"turns_per_user" nullable:"true" doc:"Turns divided by users, null without users"`
	Tokens       int64    `json:"tokens" doc:"Tokens in the range"`
	Cost         float64  `json:"cost" doc:"Estimated cost of the range in USD"`
	CostPerUser  *float64 `json:"cost_per_user" nullable:"true" doc:"Estimated cost divided by users, null without users"`
	Skills       []string `json:"skills" doc:"The 3 most called skills in the range"`
}

type Breakdown struct {
	Scope
	Range Span `json:"range" doc:"Days of the range"`
	Page[Branch]
}

type Spending struct {
	Project *Choice   `json:"project,omitempty" doc:"The project, absent for unattributed turns"`
	Users   int64     `json:"users" doc:"Members with turns attributed to it in the range"`
	Turns   int64     `json:"turns" doc:"Turns in the range"`
	Tokens  int64     `json:"tokens" doc:"Tokens in the range"`
	Cost    float64   `json:"cost" doc:"Estimated cost in the range in USD"`
	Series  []float64 `json:"series" doc:"Estimated cost of each week in weeks"`
	Budget  *float64  `json:"budget" nullable:"true" doc:"Monthly budget; null without one or unless your tandem.reports.read covers the project"`
	Spent   *float64  `json:"spent" nullable:"true" doc:"Estimated cost of all of this month's turns attributed to the project, in its report_timezone; null unless your tandem.reports.read covers the project"`
	Over    bool      `json:"over" doc:"Whether spent exceeds the budget"`
}

type Spendings struct {
	Scope
	Range Span     `json:"range" doc:"Days of the range"`
	Weeks []string `json:"weeks" format:"date" doc:"Mondays of the 12 weeks ending with the last week of the range"`
	Page[Spending]
}

type Label struct {
	Key    string  `json:"key" doc:"Key of the first label of the turns that rules can use, in the order of the registry; empty without one"`
	Value  string  `json:"value" doc:"Value of the label"`
	Users  int64   `json:"users" doc:"Members with these turns in the range"`
	Turns  int64   `json:"turns" doc:"Turns in the range"`
	Tokens int64   `json:"tokens" doc:"Tokens in the range"`
	Cost   float64 `json:"cost" doc:"Estimated cost in the range in USD"`
}

type Labeling struct {
	Scope
	Range Span `json:"range" doc:"Days of the range"`
	Page[Label]
}

type Choice struct {
	Slug     string     `json:"slug" doc:"Project slug"`
	Name     string     `json:"name" doc:"Display name"`
	Kind     string     `json:"kind" doc:"Kind"`
	Unit     *string    `json:"unit" nullable:"true" doc:"Slug path of the owning unit, null when the organization owns it"`
	Archived *time.Time `json:"archived_at" nullable:"true" doc:"Archive time, null while active"`
}

type Node struct {
	Path   string  `json:"path" doc:"Slug path"`
	Parent *string `json:"parent" nullable:"true" doc:"Slug path of the parent, null for the top of the choices"`
	Name   string  `json:"name" doc:"Display name"`
	Kind   string  `json:"kind" doc:"Kind"`
}

type Options struct {
	Organization bool     `json:"organization" doc:"Whether the whole organization can be chosen"`
	Units        []Node   `json:"units" doc:"Units that can be chosen: the covered ones and their descendants, in tree order"`
	Projects     []Choice `json:"projects" doc:"Projects that can be chosen, active first"`
	Reports      bool     `json:"reports" doc:"Whether the reporting line can be chosen"`
	Filters      []Choice `json:"filters" doc:"Every project of the organization, for the project filter"`
}

type BreakdownInput struct {
	ScopeRangeInput
	Window
	Sort string `query:"sort" enum:"name,-name,members,-members,users,-users,active_rate,-active_rate,turns,-turns,tokens,-tokens,cost,-cost" doc:"Field to sort by, - in front for descending; units by tree order, then direct members and unassigned members, when omitted"`
	Q    string `query:"q" maxLength:"200" search:"name,unit" doc:"Case-insensitive search in name, unit"`
}
