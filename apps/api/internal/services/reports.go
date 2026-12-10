package services

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mspbots/tandem/apps/api/internal/domain"
	"github.com/mspbots/tandem/apps/api/internal/models"
	"github.com/mspbots/tandem/apps/api/internal/schemas"
)

const (
	categorySkill  = "skill"
	categoryMCP    = "mcp"
	typeUnit       = "unit"
	typeDirect     = "direct"
	typeUnassigned = "unassigned"
)

var (
	memberFigures = []string{"turns", "active_days", "sessions", "tokens", "cost", "turns_per_session", "cache_hit_rate", "tool_success_rate", "interruption_rate", "subagents"}
	tokenFigures  = []string{"input", "output", "cache_read", "cache_write"}
	scopeFigures  = []string{"users", "new_users", "active_rate", "coverage", "active_days_per_user", "turns", "tokens", "cost", "cost_per_user", "cache_hit_rate"}
	reportScopes  = []string{domain.ScopeOrganization, domain.ScopeUnit, domain.ScopeProject, domain.ScopeReports}
)

var measures = map[string]func(window) *float64{
	"turns":                func(w window) *float64 { return amount(w.turns) },
	"active_days":          func(w window) *float64 { return amount(w.days) },
	"sessions":             func(w window) *float64 { return amount(w.sessions) },
	"tokens":               func(w window) *float64 { return amount(w.input + w.output + w.cacheRead + w.cacheWrite) },
	"cost":                 func(w window) *float64 { return &w.cost },
	"turns_per_session":    func(w window) *float64 { return ratio(w.turns, w.sessions) },
	"cache_hit_rate":       func(w window) *float64 { return ratio(w.cacheRead, w.input+w.cacheRead+w.cacheWrite) },
	"tool_success_rate":    func(w window) *float64 { return ratio(w.calls-w.failures, w.calls) },
	"interruption_rate":    func(w window) *float64 { return ratio(w.interruptions, w.turns) },
	"subagents":            func(w window) *float64 { return amount(w.subagents) },
	"input":                func(w window) *float64 { return amount(w.input) },
	"output":               func(w window) *float64 { return amount(w.output) },
	"cache_read":           func(w window) *float64 { return amount(w.cacheRead) },
	"cache_write":          func(w window) *float64 { return amount(w.cacheWrite) },
	"users":                func(w window) *float64 { return amount(w.users) },
	"new_users":            func(w window) *float64 { return amount(w.newcomers) },
	"active_rate":          func(w window) *float64 { return ratio(w.engaged, w.seats) },
	"coverage":             func(w window) *float64 { return ratio(w.covered, w.seats) },
	"active_days_per_user": func(w window) *float64 { return ratio(w.days, w.users) },
	"cost_per_user":        func(w window) *float64 { return domain.Ratio(w.cost, float64(w.users)) },
}

type frame struct {
	organization string
	people       []string
	filtered     bool
	project      *int64
	timezone     string
	location     *time.Location
	now          time.Time
	today        time.Time
	period       domain.Period
}

type selection struct {
	frame
	label     string
	filter    *string
	kind      string
	unit      domain.Unit
	tree      domain.Tree
	ratio     float64
	threshold int64
	members   []schemas.RosterRow
}

type reporting struct {
	Timezone  string  `json:"report_timezone"`
	Ratio     float64 `json:"heavy_user_ratio"`
	Threshold int64   `json:"low_usage_turns"`
}

type window struct {
	turns, sessions, days                int64
	input, output, cacheRead, cacheWrite int64
	interruptions, subagents             int64
	calls, failures                      int64
	users, engaged, newcomers, covered   int64
	seats                                int64
	cost                                 float64
}

type roster struct {
	seats  map[string]bool
	spans  map[string]schemas.SpansRow
	issued []schemas.IssuedRow
}

type popularity struct {
	skills, connectors, folders map[string]map[string]int64
}

type favorites struct {
	skills     []models.Use
	connectors []models.Use
}

type options struct {
	coverage     domain.Coverage
	organization bool
	reports      bool
	units        []domain.Unit
	projects     []schemas.ProjectsRow
	all          []schemas.ProjectsRow
	tree         domain.Tree
}

func (s *Services) MyReport(ctx context.Context, actor domain.Actor, in models.RangeInput) (models.Report, error) {
	member, err := s.myself(ctx, actor)
	if err != nil {
		return models.Report{}, err
	}
	return s.report(ctx, tenant(actor), member, frame{}, domain.Range(in.Range))
}

func (s *Services) MySessions(ctx context.Context, viewer domain.Viewer, in models.SessionsInput) (models.SessionPage, error) {
	member, err := s.myself(ctx, viewer)
	if err != nil {
		return models.SessionPage{}, err
	}
	return s.sessions(ctx, viewer, member, frame{}, in)
}

func (s *Services) MemberReport(ctx context.Context, viewer domain.Viewer, in models.MemberReportInput) (models.Report, error) {
	chosen, member, err := s.subject(ctx, viewer, in.Scope, in.Member, domain.Range(in.Range))
	if err != nil {
		return models.Report{}, err
	}
	return s.report(ctx, viewer.Organization, member, chosen.frame, domain.Range(in.Range))
}

func (s *Services) MemberSessions(ctx context.Context, viewer domain.Viewer, in models.MemberSessionsInput) (models.SessionPage, error) {
	chosen, member, err := s.subject(ctx, viewer, in.Scope, in.Member, domain.Range(in.Range))
	if err != nil {
		return models.SessionPage{}, err
	}
	return s.sessions(ctx, viewer, member, chosen.frame, in.SessionsInput)
}

func (s *Services) myself(ctx context.Context, actor domain.Actor) (schemas.MemberRow, error) {
	id := ""
	switch actor := actor.(type) {
	case domain.Viewer:
		if err := personal(actor); err != nil {
			return schemas.MemberRow{}, err
		}
		id = actor.Member
	case domain.Key:
		if actor.Level != domain.LevelUser {
			return schemas.MemberRow{}, domain.Forbidden("Only user keys have a report")
		}
		id = actor.Member
	}
	if tenant(actor) == "" {
		return schemas.MemberRow{}, domain.Forbidden("Select an organization first")
	}
	member, err := s.member(ctx, tenant(actor), id)
	if err != nil {
		return member, err
	}
	return member, s.can(ctx, actor, domain.ReportsRead, memberTarget(member))
}

func (s *Services) subject(ctx context.Context, viewer domain.Viewer, scope, id string, period domain.Range) (selection, schemas.MemberRow, error) {
	chosen, err := s.choose(ctx, viewer, view{permission: domain.ReportsRead, scope: scope, period: period})
	if err != nil {
		return chosen, schemas.MemberRow{}, err
	}
	if !slices.ContainsFunc(chosen.members, func(row schemas.RosterRow) bool { return row.ID == id }) {
		return chosen, schemas.MemberRow{}, domain.Missing("The member is not in this scope")
	}
	member, err := s.member(ctx, viewer.Organization, id)
	return chosen, member, err
}

func (s *Services) report(ctx context.Context, organization string, member schemas.MemberRow, scope frame, period domain.Range) (models.Report, error) {
	location, err := time.LoadLocation(member.Member.Timezone)
	if err != nil {
		return models.Report{}, fmt.Errorf("load the time zone of %s: %w", member.Member.Email, err)
	}
	now := s.now()
	today := domain.Day(now, location)
	f := frame{organization: organization, people: []string{member.Member.ID}, filtered: scope.filtered, project: scope.project,
		timezone: member.Member.Timezone, location: location, now: now, today: today, period: period.Period(today)}
	current, categories, err := s.habits(ctx, f, f.period.Window(location))
	if err != nil {
		return models.Report{}, err
	}
	previous, _, err := s.habits(ctx, f, f.period.Prior(now, location))
	if err != nil {
		return models.Report{}, err
	}
	weekly, _, err := s.habits(ctx, f, f.period.Trend().Bounds(location, 7))
	if err != nil {
		return models.Report{}, err
	}
	year := domain.Year(today)
	turns, err := s.calendar(ctx, f, year)
	if err != nil {
		return models.Report{}, err
	}
	grid, err := s.hours(ctx, f)
	if err != nil {
		return models.Report{}, err
	}
	lengths, err := s.lengths(ctx, f)
	if err != nil {
		return models.Report{}, err
	}
	mix, err := s.mix(ctx, f)
	if err != nil {
		return models.Report{}, err
	}
	used, err := s.uses(ctx, f, f.period.Window(location))
	if err != nil {
		return models.Report{}, err
	}
	yearly, err := s.uses(ctx, f, year.Window(location))
	if err != nil {
		return models.Report{}, err
	}
	folders, err := s.folders(ctx, f, f.period.Window(location))
	if err != nil {
		return models.Report{}, err
	}
	efforts, err := s.efforts(ctx, f, f.period.Window(location))
	if err != nil {
		return models.Report{}, err
	}
	sources, err := s.sources(ctx, f, f.period.Window(location))
	if err != nil {
		return models.Report{}, err
	}
	favorite := used[member.Member.ID]
	if favorite == nil {
		favorite = &favorites{skills: []models.Use{}, connectors: []models.Use{}}
	}
	tree, err := s.tree(ctx, organization)
	if err != nil {
		return models.Report{}, err
	}
	return models.Report{
		Member:     models.Person{ID: member.Member.ID, Email: member.Member.Email, Name: member.Member.Name, Unit: slugs(tree, member.Member.Unit)},
		Timezone:   member.Member.Timezone,
		Range:      f.span(),
		Weeks:      f.weeks(),
		Figures:    figures(memberFigures, current[0], previous[0], weekly),
		Tokens:     figures(tokenFigures, current[0], previous[0], weekly),
		Models:     mix,
		Days:       days(turns, year, today),
		Hours:      grid,
		Lengths:    lengths,
		Categories: tools(categories),
		Records:    records(turns, year, today, yearly[member.Member.ID]),
		Folders:    shelves(folders),
		Efforts:    efforts,
		Sources:    sources,
		Skills:     favorite.skills,
		Connectors: favorite.connectors,
	}, nil
}

func (s *Services) sessions(ctx context.Context, viewer domain.Viewer, member schemas.MemberRow, scope frame, in models.SessionsInput) (models.SessionPage, error) {
	w, err := paging(in)
	if err != nil {
		return models.SessionPage{}, err
	}
	if w.export {
		if err := s.can(ctx, viewer, domain.ReportsExport, memberTarget(member)); err != nil {
			return models.SessionPage{}, err
		}
	}
	location, err := time.LoadLocation(member.Member.Timezone)
	if err != nil {
		return models.SessionPage{}, fmt.Errorf("load the time zone of %s: %w", member.Member.Email, err)
	}
	period := domain.Range(in.Range).Period(domain.Day(s.now(), location))
	rows, err := s.store.MemberSessions(ctx, schemas.MemberSessionsParams{
		Timezone:     member.Member.Timezone,
		Organization: viewer.Organization,
		Member:       member.Member.ID,
		Filtered:     scope.filtered,
		Project:      scope.project,
		Since:        period.Since(location),
		Until:        period.Until(location),
	})
	if err != nil {
		return models.SessionPage{}, fmt.Errorf("list the sessions of %s: %w", member.Member.Email, err)
	}
	totals := map[string]models.SessionDay{}
	items := make([]models.SessionItem, 0, len(rows))
	for _, row := range rows {
		date := row.Day.Format(time.DateOnly)
		total := totals[date]
		total.Date, total.Sessions, total.Turns = date, total.Sessions+1, total.Turns+row.Turns
		totals[date] = total
		items = append(items, models.SessionItem{Date: date, Session: row.Session, Folder: optional(row.Folder), Runtime: row.Runtime, Started: row.Started, Turns: row.Turns, Tokens: row.Tokens, Cost: row.Cost})
	}
	page := models.SessionPage{Page: sessionCatalog.apply(items, in, w), Days: []models.SessionDay{}}
	for _, item := range page.Items {
		if !slices.ContainsFunc(page.Days, func(day models.SessionDay) bool { return day.Date == item.Date }) {
			page.Days = append(page.Days, totals[item.Date])
		}
	}
	return page, s.exported(ctx, audit{organization: viewer.Organization, actor: viewer, action: domain.ReportsExport}, w, len(page.Items))
}

var sessionCatalog = catalog[models.SessionItem]{
	key: func(i models.SessionItem) string { return i.Date + " " + i.Session },
	sorts: map[string]func(models.SessionItem) any{
		"started_at": func(i models.SessionItem) any { return i.Started },
		"turns":      func(i models.SessionItem) any { return i.Turns },
		"tokens":     func(i models.SessionItem) any { return i.Tokens },
		"cost":       func(i models.SessionItem) any { return i.Cost },
	},
	filters: map[string]func(models.SessionItem) []string{
		"folder": func(i models.SessionItem) []string { return present(i.Folder) },
	},
	search: []func(models.SessionItem) string{
		func(i models.SessionItem) string { return plain(i.Folder) },
		func(i models.SessionItem) string { return i.Session },
	},
}

func (s *Services) options(ctx context.Context, viewer domain.Viewer, permission string) (options, error) {
	entitlements, err := s.entitlements(ctx, viewer)
	if err != nil {
		return options{}, err
	}
	coverage := cover(entitlements, permission)
	tree, err := s.tree(ctx, viewer.Organization)
	if err != nil {
		return options{}, err
	}
	all, err := s.store.Projects(ctx, schemas.ProjectsParams{Organization: viewer.Organization, Whole: true, Paths: []string{}, Projects: []int64{}})
	if err != nil {
		return options{}, fmt.Errorf("list the projects: %w", err)
	}
	choices := options{coverage: coverage, organization: coverage.Whole, tree: tree, all: all}
	for _, g := range entitlements {
		if g.Scope.Type == domain.ScopeReports && slices.Contains(g.Permissions, permission) {
			choices.reports = true
		}
	}
	choices.reports = choices.reports || coverage.Whole
	for _, unit := range tree.Units() {
		if coverage.Unit(unit.Path) {
			choices.units = append(choices.units, unit)
		}
	}
	slices.SortStableFunc(choices.units, func(a, b domain.Unit) int { return cmp.Compare(tree.SlugPath(a.ID), tree.SlugPath(b.ID)) })
	for _, row := range all {
		if coverage.Covers(domain.ProjectTarget(row.Project.ID, row.Path)) {
			choices.projects = append(choices.projects, row)
		}
	}
	return choices, nil
}

func (o options) empty() bool {
	return !o.organization && !o.reports && len(o.units) == 0 && len(o.projects) == 0
}

func (o options) fallback() string {
	switch {
	case o.organization:
		return domain.ScopeOrganization
	case len(o.units) > 0:
		return domain.Reference{Type: domain.ScopeUnit, Value: o.tree.SlugPath(o.units[0].ID)}.String()
	case len(o.projects) > 0:
		return domain.Reference{Type: domain.ScopeProject, Value: o.projects[0].Project.Slug}.String()
	}
	return domain.ScopeReports
}

func (s *Services) Scopes(ctx context.Context, viewer domain.Viewer) (models.Options, error) {
	if err := admitted(viewer); err != nil {
		return models.Options{}, err
	}
	choices, err := s.options(ctx, viewer, domain.ReportsRead)
	if err != nil {
		return models.Options{}, err
	}
	if choices.empty() {
		return models.Options{}, domain.Denial{Permission: domain.ReportsRead}
	}
	result := models.Options{Organization: choices.organization, Reports: choices.reports, Units: []models.Node{}, Projects: []models.Choice{}, Filters: []models.Choice{}}
	for _, unit := range choices.units {
		node := models.Node{Path: choices.tree.SlugPath(unit.ID), Name: unit.Name, Kind: unit.Kind}
		if unit.Parent != nil && choices.coverage.Unit(parentPath(unit.Path)) {
			node.Parent = new(choices.tree.SlugPath(*unit.Parent))
		}
		result.Units = append(result.Units, node)
	}
	for _, row := range choices.projects {
		result.Projects = append(result.Projects, choice(row, choices.tree))
	}
	for _, row := range choices.all {
		result.Filters = append(result.Filters, choice(row, choices.tree))
	}
	return result, nil
}

func choice(row schemas.ProjectsRow, tree domain.Tree) models.Choice {
	return models.Choice{Slug: row.Project.Slug, Name: row.Project.Name, Kind: row.Project.Kind, Unit: slugs(tree, row.Project.Unit), Archived: row.Project.Archived}
}

func parentPath(path string) string {
	if index := strings.LastIndex(path, "."); index >= 0 {
		return path[:index]
	}
	return ""
}

type view struct {
	permission string
	scope      string
	project    string
	period     domain.Range
}

func (s *Services) choose(ctx context.Context, viewer domain.Viewer, c view) (selection, error) {
	if err := admitted(viewer); err != nil {
		return selection{}, err
	}
	choices, err := s.options(ctx, viewer, c.permission)
	if err != nil {
		return selection{}, err
	}
	if choices.empty() {
		return selection{}, domain.Denial{Permission: c.permission}
	}
	if c.scope == "" {
		c.scope = choices.fallback()
	}
	reference, err := domain.ParseReference(c.scope, reportScopes...)
	if err != nil {
		return selection{}, err
	}
	chosen := selection{label: reference.String(), kind: reference.Type, tree: choices.tree}
	chain := domain.Chain(nil, "")
	var participants int64
	switch reference.Type {
	case domain.ScopeOrganization:
		if !choices.organization {
			return chosen, domain.Denial{Permission: c.permission}
		}
	case domain.ScopeUnit:
		unit, found := choices.tree.Find(reference.Value)
		if reference.Value == "" || !found {
			return chosen, domain.Invalid("A unit scope needs the slug path of an existing unit")
		}
		if !choices.coverage.Unit(unit.Path) {
			return chosen, domain.Denial{Permission: c.permission}
		}
		chosen.unit, chain = unit, domain.Chain(nil, unit.Path)
	case domain.ScopeProject:
		index := slices.IndexFunc(choices.all, func(row schemas.ProjectsRow) bool { return row.Project.Slug == reference.Value })
		if index < 0 {
			return chosen, domain.Missing(fmt.Sprintf("Project %s not found", reference.Value))
		}
		project := choices.all[index]
		if !choices.coverage.Covers(domain.ProjectTarget(project.Project.ID, project.Path)) {
			return chosen, domain.Denial{Permission: c.permission}
		}
		participants, chain = project.Project.ID, domain.Chain(&project.Project.ID, plain(project.Path))
		chosen.filtered, chosen.project = true, &participants
	case domain.ScopeReports:
		if !choices.reports {
			return chosen, domain.Denial{Permission: c.permission}
		}
		member, err := s.member(ctx, viewer.Organization, viewer.Member)
		if err != nil {
			return chosen, err
		}
		chain = domain.Chain(nil, plain(member.Path))
	}
	if c.project != "" {
		if reference.Type == domain.ScopeProject {
			return chosen, domain.Invalid("A project scope takes no project filter")
		}
		chosen.filtered, chosen.filter = true, &c.project
		if c.project != unattributed {
			index := slices.IndexFunc(choices.all, func(row schemas.ProjectsRow) bool { return row.Project.Slug == c.project })
			if index < 0 {
				return chosen, domain.Missing(fmt.Sprintf("Project %s not found", c.project))
			}
			chosen.project = &choices.all[index].Project.ID
		}
	}
	resolved, err := s.effective(ctx, s.store, viewer.Organization, chain)
	if err != nil {
		return chosen, err
	}
	settings, err := decode[reporting](resolved)
	if err != nil {
		return chosen, err
	}
	location, err := time.LoadLocation(settings.Timezone)
	if err != nil {
		return chosen, fmt.Errorf("load report_timezone %q: %w", settings.Timezone, err)
	}
	now := s.now()
	today := domain.Day(now, location)
	chosen.organization, chosen.timezone, chosen.location, chosen.now, chosen.today = viewer.Organization, settings.Timezone, location, now, today
	chosen.period, chosen.ratio, chosen.threshold = c.period.Period(today), settings.Ratio, settings.Threshold
	query := schemas.RosterParams{Organization: viewer.Organization, Fresh: domain.Fresh(now), Paths: []string{}, Members: []string{}}
	switch reference.Type {
	case domain.ScopeOrganization:
		query.Whole = true
	case domain.ScopeUnit:
		query.Paths = []string{chosen.unit.Path}
	case domain.ScopeProject:
		trend := chosen.period.Trend()
		if query.Members, err = s.store.Participants(ctx, schemas.ParticipantsParams{Organization: viewer.Organization, Project: participants,
			Since: trend.Since(location), Until: trend.Until(location)}); err != nil {
			return chosen, fmt.Errorf("find the members of the project: %w", err)
		}
	case domain.ScopeReports:
		if query.Members, err = s.store.Reports(ctx, schemas.ReportsParams{Organization: viewer.Organization, Member: viewer.Member}); err != nil {
			return chosen, fmt.Errorf("trace the reporting line: %w", err)
		}
	}
	if chosen.members, err = s.store.Roster(ctx, query); err != nil {
		return chosen, fmt.Errorf("list the members of %s: %w", chosen.label, err)
	}
	chosen.people = make([]string, 0, len(chosen.members))
	for _, person := range chosen.members {
		chosen.people = append(chosen.people, person.ID)
	}
	return chosen, nil
}

func (c selection) scope() models.Scope {
	return models.Scope{Scope: c.label, Project: c.filter, Timezone: c.timezone}
}

func (s *Services) Overview(ctx context.Context, viewer domain.Viewer, in models.ScopeRangeInput) (models.Overview, error) {
	chosen, err := s.choose(ctx, viewer, view{permission: domain.ReportsRead, scope: in.Scope, project: in.Project, period: domain.Range(in.Range)})
	if err != nil {
		return models.Overview{}, err
	}
	f := chosen.frame
	team, err := s.roster(ctx, chosen)
	if err != nil {
		return models.Overview{}, err
	}
	bounds := f.period.Window(f.location)
	prior := f.period.Prior(f.now, f.location)
	trend := f.period.Trend().Bounds(f.location, 7)
	rows, err := s.totals(ctx, f, bounds)
	if err != nil {
		return models.Overview{}, err
	}
	earlier, err := s.totals(ctx, f, prior)
	if err != nil {
		return models.Overview{}, err
	}
	weekly, err := s.totals(ctx, f, trend)
	if err != nil {
		return models.Overview{}, err
	}
	mix, err := s.mix(ctx, f)
	if err != nil {
		return models.Overview{}, err
	}
	grid, err := s.hours(ctx, f)
	if err != nil {
		return models.Overview{}, err
	}
	efforts, err := s.efforts(ctx, f, bounds)
	if err != nil {
		return models.Overview{}, err
	}
	sources, err := s.sources(ctx, f, bounds)
	if err != nil {
		return models.Overview{}, err
	}
	current, err := s.popular(ctx, f, bounds)
	if err != nil {
		return models.Overview{}, err
	}
	previous, err := s.popular(ctx, f, prior)
	if err != nil {
		return models.Overview{}, err
	}
	turns := map[string]int64{}
	for _, row := range rows {
		turns[row.Member] = row.Turns
	}
	values := make([]int64, 0, len(turns)+len(team.seats))
	for member, value := range turns {
		if !team.seats[member] {
			values = append(values, value)
		}
	}
	for member := range team.seats {
		values = append(values, turns[member])
	}
	return models.Overview{
		Scope:        chosen.scope(),
		Range:        f.span(),
		Weeks:        f.weeks(),
		Figures:      figures(scopeFigures, team.windows(rows, bounds, f.now)[0], team.windows(earlier, prior, f.now)[0], team.windows(weekly, trend, f.now)),
		Models:       mix,
		Funnel:       team.funnel(turns, f.period.End(f.now, f.location), chosen.ratio),
		Distribution: buckets(values, domain.TurnBounds),
		Hours:        grid,
		Skills:       rank(current.skills, previous.skills),
		Connectors:   rank(current.connectors, previous.connectors),
		Folders:      rank(current.folders, previous.folders),
		Efforts:      efforts,
		Sources:      sources,
	}, nil
}

func (s *Services) listing(ctx context.Context, viewer domain.Viewer, in any, c view) (selection, pager, error) {
	w, err := paging(in)
	if err != nil {
		return selection{}, w, err
	}
	c.permission = domain.ReportsRead
	if w.export {
		c.permission = domain.ReportsExport
	}
	chosen, err := s.choose(ctx, viewer, c)
	return chosen, w, err
}

func (s *Services) Activities(ctx context.Context, viewer domain.Viewer, in models.ActivitiesInput) (models.Activities, error) {
	chosen, w, err := s.listing(ctx, viewer, in, view{scope: in.Scope, project: in.Project, period: domain.Range(in.Range)})
	if err != nil {
		return models.Activities{}, err
	}
	members, err := s.activities(ctx, chosen)
	if err != nil {
		return models.Activities{}, err
	}
	page := activityCatalog.apply(members, in, w)
	return models.Activities{Scope: chosen.scope(), Range: chosen.span(), Page: page}, s.exported(ctx, audit{organization: viewer.Organization, actor: viewer, action: domain.ReportsExport}, w, len(page.Items))
}

func (s *Services) List(ctx context.Context, viewer domain.Viewer, in models.ListInput) (models.List, error) {
	chosen, w, err := s.listing(ctx, viewer, in, view{scope: in.Scope, period: domain.RangeWeek})
	if err != nil {
		return models.List{}, err
	}
	lists, err := s.segment(ctx, chosen)
	if err != nil {
		return models.List{}, err
	}
	page := activityCatalog.apply(lists[domain.Kind(in.Kind)], in, w)
	return models.List{
		Activities: models.Activities{Scope: chosen.scope(), Range: chosen.span(), Page: page},
		Segments:   models.Segments{Heavy: int64(len(lists[domain.KindHeavy])), Low: int64(len(lists[domain.KindLow])), Idle: int64(len(lists[domain.KindIdle]))},
	}, s.exported(ctx, audit{organization: viewer.Organization, actor: viewer, action: domain.ReportsExport}, w, len(page.Items))
}

func (s *Services) Breakdown(ctx context.Context, viewer domain.Viewer, in models.BreakdownInput) (models.Breakdown, error) {
	chosen, w, err := s.listing(ctx, viewer, in, view{scope: in.Scope, project: in.Project, period: domain.Range(in.Range)})
	if err != nil {
		return models.Breakdown{}, err
	}
	branches, err := s.branches(ctx, chosen)
	if err != nil {
		return models.Breakdown{}, err
	}
	page := branchCatalog.apply(branches, in, w)
	return models.Breakdown{Scope: chosen.scope(), Range: chosen.span(), Page: page}, s.exported(ctx, audit{organization: viewer.Organization, actor: viewer, action: domain.ReportsExport}, w, len(page.Items))
}

func (s *Services) Spendings(ctx context.Context, viewer domain.Viewer, in models.ProjectsReportInput) (models.Spendings, error) {
	chosen, w, err := s.listing(ctx, viewer, in, view{scope: in.Scope, period: domain.Range(in.Range)})
	if err != nil {
		return models.Spendings{}, err
	}
	projects, err := s.spendings(ctx, viewer, chosen)
	if err != nil {
		return models.Spendings{}, err
	}
	page := spendingCatalog.apply(projects, in, w)
	return models.Spendings{Scope: chosen.scope(), Range: chosen.span(), Weeks: chosen.weeks(), Page: page}, s.exported(ctx, audit{organization: viewer.Organization, actor: viewer, action: domain.ReportsExport}, w, len(page.Items))
}

func (s *Services) Labels(ctx context.Context, viewer domain.Viewer, in models.LabelsInput) (models.Labeling, error) {
	chosen, w, err := s.listing(ctx, viewer, in, view{scope: in.Scope, project: in.Project, period: domain.Range(in.Range)})
	if err != nil {
		return models.Labeling{}, err
	}
	labels, err := s.labels(ctx, chosen.frame)
	if err != nil {
		return models.Labeling{}, err
	}
	page := labelCatalog.apply(labels, in, w)
	return models.Labeling{Scope: chosen.scope(), Range: chosen.span(), Page: page}, s.exported(ctx, audit{organization: viewer.Organization, actor: viewer, action: domain.ReportsExport}, w, len(page.Items))
}

var activityCatalog = catalog[models.Activity]{
	key: func(a models.Activity) string { return a.Member },
	sorts: map[string]func(models.Activity) any{
		"name":        func(a models.Activity) any { return a.Name },
		"unit":        func(a models.Activity) any { return a.Unit },
		"active_days": func(a models.Activity) any { return a.Days },
		"sessions":    func(a models.Activity) any { return a.Sessions },
		"turns":       func(a models.Activity) any { return a.Turns },
		"tokens":      func(a models.Activity) any { return a.Tokens },
		"cost":        func(a models.Activity) any { return a.Cost },
		"seen_at":     func(a models.Activity) any { return a.Seen },
	},
	filters: map[string]func(models.Activity) []string{
		"unit":    func(a models.Activity) []string { return ancestry(a.Unit) },
		"account": func(a models.Activity) []string { return one(a.Account) },
		"status":  func(a models.Activity) []string { return one(a.Status) },
		"plugin":  func(a models.Activity) []string { return one(a.Plugin) },
	},
	search: []func(models.Activity) string{
		func(a models.Activity) string { return a.Name },
		func(a models.Activity) string { return a.Email },
	},
}

var branchCatalog = catalog[models.Branch]{
	key: func(b models.Branch) string { return b.Type + " " + plain(b.Unit) },
	sorts: map[string]func(models.Branch) any{
		"name":        func(b models.Branch) any { return b.Name },
		"members":     func(b models.Branch) any { return b.Members },
		"users":       func(b models.Branch) any { return b.Users },
		"active_rate": func(b models.Branch) any { return b.ActiveRate },
		"turns":       func(b models.Branch) any { return b.Turns },
		"tokens":      func(b models.Branch) any { return b.Tokens },
		"cost":        func(b models.Branch) any { return b.Cost },
	},
	search: []func(models.Branch) string{
		func(b models.Branch) string { return plain(b.Name) },
		func(b models.Branch) string { return plain(b.Unit) },
	},
}

var spendingCatalog = catalog[models.Spending]{
	key: func(p models.Spending) string {
		if p.Project == nil {
			return ""
		}
		return p.Project.Slug
	},
	sorts: map[string]func(models.Spending) any{
		"name": func(p models.Spending) any {
			if p.Project == nil {
				return (*string)(nil)
			}
			return &p.Project.Name
		},
		"users":  func(p models.Spending) any { return p.Users },
		"turns":  func(p models.Spending) any { return p.Turns },
		"tokens": func(p models.Spending) any { return p.Tokens },
		"cost":   func(p models.Spending) any { return p.Cost },
		"spent":  func(p models.Spending) any { return p.Spent },
	},
	filters: map[string]func(models.Spending) []string{
		"kind": func(p models.Spending) []string {
			if p.Project == nil {
				return nil
			}
			return one(p.Project.Kind)
		},
	},
	search: []func(models.Spending) string{
		func(p models.Spending) string {
			if p.Project == nil {
				return ""
			}
			return p.Project.Name + " " + p.Project.Slug
		},
	},
}

var labelCatalog = catalog[models.Label]{
	key: func(l models.Label) string { return l.Key + " " + l.Value },
	sorts: map[string]func(models.Label) any{
		"users":  func(l models.Label) any { return l.Users },
		"turns":  func(l models.Label) any { return l.Turns },
		"tokens": func(l models.Label) any { return l.Tokens },
		"cost":   func(l models.Label) any { return l.Cost },
	},
	filters: map[string]func(models.Label) []string{
		"key": func(l models.Label) []string { return one(l.Key) },
	},
	search: []func(models.Label) string{
		func(l models.Label) string { return l.Value },
	},
}

func (f frame) span() models.Span {
	return models.Span{From: f.period.First.Format(time.DateOnly), To: f.period.Last().Format(time.DateOnly), Elapsed: int64(domain.Elapsed(f.period, f.today))}
}

func (f frame) weeks() []string {
	trend := f.period.Trend()
	list := make([]string, 0, trend.Days/7)
	for offset := 0; offset < trend.Days; offset += 7 {
		list = append(list, trend.First.AddDate(0, 0, offset).Format(time.DateOnly))
	}
	return list
}

func (s *Services) totals(ctx context.Context, f frame, bounds []time.Time) ([]schemas.TotalsRow, error) {
	rows, err := s.store.Totals(ctx, schemas.TotalsParams{Bounds: bounds, Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project, Timezone: f.timezone})
	if err != nil {
		return nil, fmt.Errorf("sum the usage: %w", err)
	}
	return rows, nil
}

func (s *Services) habits(ctx context.Context, f frame, bounds []time.Time) ([]window, []schemas.CategoriesRow, error) {
	rows, err := s.totals(ctx, f, bounds)
	if err != nil {
		return nil, nil, err
	}
	calls, err := s.store.Categories(ctx, schemas.CategoriesParams{Bounds: bounds, Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project})
	if err != nil {
		return nil, nil, fmt.Errorf("count the tool calls: %w", err)
	}
	windows := split(rows, bounds)
	for _, row := range calls {
		windows[row.Bin-1].calls += row.Calls
		windows[row.Bin-1].failures += row.Failures
	}
	return windows, calls, nil
}

func (s *Services) calendar(ctx context.Context, f frame, year domain.Period) (map[time.Time]int64, error) {
	lead := year.Lead()
	rows, err := s.totals(ctx, f, lead.Bounds(f.location, 1))
	if err != nil {
		return nil, err
	}
	turns := make(map[time.Time]int64, len(rows))
	for _, row := range rows {
		turns[lead.First.AddDate(0, 0, int(row.Bin)-1)] += row.Turns
	}
	return turns, nil
}

func (s *Services) hours(ctx context.Context, f frame) ([7][24]int64, error) {
	var grid [7][24]int64
	rows, err := s.store.Hours(ctx, schemas.HoursParams{Timezone: f.timezone, Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project,
		Since: f.period.Since(f.location), Until: f.period.Until(f.location)})
	if err != nil {
		return grid, fmt.Errorf("count the turns by hour: %w", err)
	}
	for _, row := range rows {
		grid[row.Weekday-1][row.Hour] = row.Turns
	}
	return grid, nil
}

func (s *Services) lengths(ctx context.Context, f frame) ([]models.Bucket, error) {
	counts, err := s.store.Lengths(ctx, schemas.LengthsParams{Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project,
		Since: f.period.Since(f.location), Until: f.period.Until(f.location)})
	if err != nil {
		return nil, fmt.Errorf("count the turns by session: %w", err)
	}
	return buckets(counts, domain.LengthBounds), nil
}

func (s *Services) mix(ctx context.Context, f frame) ([]models.Model, error) {
	trend := f.period.Trend()
	rows, err := s.store.Models(ctx, schemas.ModelsParams{Bounds: trend.Bounds(f.location, 7), Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project})
	if err != nil {
		return nil, fmt.Errorf("sum the tokens by model: %w", err)
	}
	weeks := trend.Days / 7
	first := weeks - f.period.Days/7 + 1
	list := []models.Model{}
	index := map[string]int{}
	for _, row := range rows {
		position, found := index[row.Model]
		if !found {
			position = len(list)
			index[row.Model] = position
			list = append(list, models.Model{Model: row.Model, Series: make([]int64, weeks)})
		}
		item := &list[position]
		item.Series[row.Bin-1] = row.Tokens
		if int(row.Bin) < first {
			continue
		}
		item.Tokens += row.Tokens
		if row.Priced > 0 {
			cost := row.Cost
			if item.Cost != nil {
				cost += *item.Cost
			}
			item.Cost = &cost
		}
	}
	total := func(item models.Model) int64 {
		var sum int64
		for _, tokens := range item.Series {
			sum += tokens
		}
		return sum
	}
	slices.SortFunc(list, func(a, b models.Model) int {
		return cmp.Or(cmp.Compare(b.Tokens, a.Tokens), cmp.Compare(total(b), total(a)), cmp.Compare(a.Model, b.Model))
	})
	return list, nil
}

func (s *Services) uses(ctx context.Context, f frame, bounds []time.Time) (map[string]*favorites, error) {
	rows, err := s.store.Targets(ctx, schemas.TargetsParams{Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project, Since: bounds[0], Until: bounds[1]})
	if err != nil {
		return nil, fmt.Errorf("count the skills and MCP servers: %w", err)
	}
	used := map[string]*favorites{}
	for _, row := range rows {
		if used[row.Member] == nil {
			used[row.Member] = &favorites{skills: []models.Use{}, connectors: []models.Use{}}
		}
		used[row.Member].add(string(row.Category), row.Target, row.Calls)
	}
	for _, favorite := range used {
		favorite.sort()
	}
	return used, nil
}

func (s *Services) folders(ctx context.Context, f frame, bounds []time.Time) ([]schemas.FoldersRow, error) {
	rows, err := s.store.Folders(ctx, schemas.FoldersParams{Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project, Since: bounds[0], Until: bounds[1]})
	if err != nil {
		return nil, fmt.Errorf("count the turns by folder: %w", err)
	}
	return rows, nil
}

func (s *Services) efforts(ctx context.Context, f frame, bounds []time.Time) ([]models.Effort, error) {
	rows, err := s.store.Efforts(ctx, schemas.EffortsParams{Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project, Since: bounds[0], Until: bounds[1]})
	if err != nil {
		return nil, fmt.Errorf("count the turns by effort: %w", err)
	}
	list := make([]models.Effort, 0, len(rows))
	for _, row := range rows {
		list = append(list, models.Effort{Model: optional(row.Model), Effort: optional(row.Effort), Turns: row.Turns, Tokens: row.Tokens, Cost: row.Cost})
	}
	return list, nil
}

func (s *Services) sources(ctx context.Context, f frame, bounds []time.Time) ([]models.Source, error) {
	rows, err := s.store.Sources(ctx, schemas.SourcesParams{Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project, Since: bounds[0], Until: bounds[1]})
	if err != nil {
		return nil, fmt.Errorf("count the turns by source: %w", err)
	}
	list := make([]models.Source, 0, len(rows))
	for _, row := range rows {
		list = append(list, models.Source{Runtime: row.Runtime, Entrypoint: optional(row.Entrypoint), Origin: optional(row.Origin), Turns: row.Turns, Users: row.Users, Tokens: row.Tokens, Cost: row.Cost})
	}
	return list, nil
}

func (s *Services) popular(ctx context.Context, f frame, bounds []time.Time) (popularity, error) {
	result := popularity{skills: map[string]map[string]int64{}, connectors: map[string]map[string]int64{}, folders: map[string]map[string]int64{}}
	used, err := s.uses(ctx, f, bounds)
	if err != nil {
		return result, err
	}
	for member, favorite := range used {
		for _, use := range favorite.skills {
			count(result.skills, use.Name, member, use.Calls)
		}
		for _, use := range favorite.connectors {
			count(result.connectors, use.Name, member, use.Calls)
		}
	}
	rows, err := s.folders(ctx, f, bounds)
	if err != nil {
		return result, err
	}
	for _, row := range rows {
		if row.Folder != "" {
			count(result.folders, row.Folder, row.Member, row.Turns)
		}
	}
	return result, nil
}

func (s *Services) roster(ctx context.Context, chosen selection) (roster, error) {
	team := roster{seats: map[string]bool{}, spans: map[string]schemas.SpansRow{}}
	for _, person := range chosen.members {
		if seated(person) {
			team.seats[person.ID] = true
		}
	}
	spans, err := s.store.Spans(ctx, schemas.SpansParams{Organization: chosen.organization, Members: chosen.people, Filtered: chosen.filtered, Project: chosen.project})
	if err != nil {
		return team, fmt.Errorf("find the first and last turns of %s: %w", chosen.label, err)
	}
	for _, row := range spans {
		team.spans[row.Member] = row
	}
	team.issued, err = s.store.Issued(ctx, schemas.IssuedParams{Organization: chosen.organization, Members: chosen.people})
	if err != nil {
		return team, fmt.Errorf("list the tokens of %s: %w", chosen.label, err)
	}
	return team, nil
}

func (s *Services) activities(ctx context.Context, chosen selection) ([]models.Activity, error) {
	f := chosen.frame
	rows, err := s.totals(ctx, f, f.period.Window(f.location))
	if err != nil {
		return nil, err
	}
	usage := make(map[string]schemas.TotalsRow, len(rows))
	for _, row := range rows {
		usage[row.Member] = row
	}
	daily, err := s.totals(ctx, f, f.period.Bounds(f.location, 1))
	if err != nil {
		return nil, err
	}
	turns := map[string][]int64{}
	for _, row := range daily {
		if turns[row.Member] == nil {
			turns[row.Member] = make([]int64, f.period.Days)
		}
		turns[row.Member][row.Bin-1] = row.Turns
	}
	used, err := s.uses(ctx, f, f.period.Window(f.location))
	if err != nil {
		return nil, err
	}
	spans, err := s.store.Spans(ctx, schemas.SpansParams{Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project})
	if err != nil {
		return nil, fmt.Errorf("find the last turns of %s: %w", chosen.label, err)
	}
	seen := make(map[string]time.Time, len(spans))
	for _, row := range spans {
		seen[row.Member] = row.Last
	}
	elapsed := domain.Elapsed(f.period, f.today)
	list := make([]models.Activity, 0, len(chosen.members))
	for _, person := range chosen.members {
		row, active := usage[person.ID]
		if person.Status != schemas.StatusActive && !active {
			continue
		}
		item := models.Activity{
			Member:     person.ID,
			Email:      person.Email,
			Name:       person.Name,
			Unit:       slugs(chosen.tree, person.Unit),
			Account:    string(person.Account),
			Status:     string(person.Status),
			Days:       row.Days,
			Sessions:   row.Sessions,
			Turns:      row.Turns,
			Tokens:     row.Input + row.Output + row.CacheRead + row.CacheWrite,
			Cost:       row.Cost,
			Series:     make([]*int64, f.period.Days),
			Skills:     []string{},
			Connectors: []string{},
			Plugin:     string(domain.Plugin(person.Bound, person.Silent, person.Fresh)),
		}
		for day := range elapsed {
			var value int64
			if counts := turns[person.ID]; counts != nil {
				value = counts[day]
			}
			item.Series[day] = &value
		}
		if favorite := used[person.ID]; favorite != nil {
			item.Skills, item.Connectors = names(favorite.skills), names(favorite.connectors)
		}
		if last, found := seen[person.ID]; found {
			item.Seen = &last
		}
		list = append(list, item)
	}
	return list, nil
}

func (s *Services) segment(ctx context.Context, chosen selection) (map[domain.Kind][]models.Activity, error) {
	activities, err := s.activities(ctx, chosen)
	if err != nil {
		return nil, err
	}
	since, until := domain.Idle(chosen.now)
	rows, err := s.totals(ctx, chosen.frame, []time.Time{since, until})
	if err != nil {
		return nil, err
	}
	recent := make(map[string]bool, len(rows))
	for _, row := range rows {
		recent[row.Member] = true
	}
	var counts []int64
	for _, person := range activities {
		if person.Turns > 0 {
			counts = append(counts, person.Turns)
		}
	}
	heavy := domain.Heavy(counts, chosen.ratio)
	lists := map[domain.Kind][]models.Activity{domain.KindHeavy: {}, domain.KindLow: {}, domain.KindIdle: {}}
	for _, person := range activities {
		if person.Turns > 0 && heavy(person.Turns) {
			lists[domain.KindHeavy] = append(lists[domain.KindHeavy], person)
		}
		if person.Status != string(schemas.StatusActive) || person.Account == string(schemas.AccountNone) {
			continue
		}
		if person.Turns < chosen.threshold {
			lists[domain.KindLow] = append(lists[domain.KindLow], person)
		}
		if !recent[person.Member] {
			lists[domain.KindIdle] = append(lists[domain.KindIdle], person)
		}
	}
	slices.SortStableFunc(lists[domain.KindHeavy], func(a, b models.Activity) int { return cmp.Compare(b.Turns, a.Turns) })
	slices.SortStableFunc(lists[domain.KindLow], func(a, b models.Activity) int { return cmp.Compare(a.Turns, b.Turns) })
	return lists, nil
}

type branch struct {
	kind string
	unit *domain.Unit
}

func (b branch) holds(person schemas.RosterRow) bool {
	switch b.kind {
	case typeUnassigned:
		return person.Unit == nil
	case typeDirect:
		return person.Unit != nil && *person.Unit == b.unit.ID
	}
	return person.Path != nil && domain.Within(*person.Path, b.unit.Path)
}

func (s *Services) branches(ctx context.Context, chosen selection) ([]models.Branch, error) {
	f := chosen.frame
	tree := chosen.tree
	var keys []branch
	switch chosen.kind {
	case domain.ScopeUnit:
		for _, child := range tree.Children(&chosen.unit.ID) {
			keys = append(keys, branch{kind: typeUnit, unit: &child})
		}
		keys = append(keys, branch{kind: typeDirect, unit: &chosen.unit})
	case domain.ScopeOrganization:
		for _, top := range tree.Children(nil) {
			keys = append(keys, branch{kind: typeUnit, unit: &top})
		}
		keys = append(keys, branch{kind: typeUnassigned})
	default:
		for _, top := range tree.Children(nil) {
			if slices.ContainsFunc(chosen.members, branch{kind: typeUnit, unit: &top}.holds) {
				keys = append(keys, branch{kind: typeUnit, unit: &top})
			}
		}
		keys = append(keys, branch{kind: typeUnassigned})
	}
	rows, err := s.totals(ctx, f, f.period.Window(f.location))
	if err != nil {
		return nil, err
	}
	usage := make(map[string]schemas.TotalsRow, len(rows))
	for _, row := range rows {
		usage[row.Member] = row
	}
	used, err := s.uses(ctx, f, f.period.Window(f.location))
	if err != nil {
		return nil, err
	}
	list := []models.Branch{}
	for _, key := range keys {
		item := models.Branch{Type: key.kind, Skills: []string{}}
		if key.unit != nil {
			item.Unit, item.Name = new(tree.SlugPath(key.unit.ID)), &key.unit.Name
			item.Children = key.kind == typeUnit && len(tree.Children(&key.unit.ID)) > 0
		}
		var engaged int64
		var skills favorites
		for _, person := range chosen.members {
			if !key.holds(person) {
				continue
			}
			if person.Status == schemas.StatusActive {
				item.Members++
			}
			row, found := usage[person.ID]
			if seated(person) {
				item.Seats++
				if found {
					engaged++
				}
			}
			if found {
				item.Users++
				item.Turns += row.Turns
				item.Tokens += row.Input + row.Output + row.CacheRead + row.CacheWrite
				item.Cost += row.Cost
			}
			if favorite := used[person.ID]; favorite != nil {
				for _, use := range favorite.skills {
					skills.skills = tally(skills.skills, use.Name, use.Calls)
				}
			}
		}
		if item.Members == 0 && item.Users == 0 {
			continue
		}
		skills.sort()
		item.Skills = names(skills.skills)
		item.ActiveRate = ratio(engaged, item.Seats)
		item.TurnsPerUser = ratio(item.Turns, item.Users)
		item.CostPerUser = domain.Ratio(item.Cost, float64(item.Users))
		list = append(list, item)
	}
	return list, nil
}

func (s *Services) spendings(ctx context.Context, viewer domain.Viewer, chosen selection) ([]models.Spending, error) {
	f := chosen.frame
	trend := f.period.Trend().Bounds(f.location, 7)
	current, err := s.store.ProjectTotals(ctx, schemas.ProjectTotalsParams{Bounds: f.period.Window(f.location), Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project})
	if err != nil {
		return nil, fmt.Errorf("sum the usage by project: %w", err)
	}
	weekly, err := s.store.ProjectTotals(ctx, schemas.ProjectTotalsParams{Bounds: trend, Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project})
	if err != nil {
		return nil, fmt.Errorf("sum the weekly cost by project: %w", err)
	}
	rows := map[int64]*models.Spending{}
	var none *models.Spending
	entry := func(project *int64) *models.Spending {
		if project == nil {
			if none == nil {
				none = &models.Spending{Series: make([]float64, len(trend)-1)}
			}
			return none
		}
		if rows[*project] == nil {
			rows[*project] = &models.Spending{Series: make([]float64, len(trend)-1)}
		}
		return rows[*project]
	}
	for _, row := range current {
		item := entry(row.Project)
		item.Users, item.Turns, item.Tokens, item.Cost = row.Users, row.Turns, row.Tokens, row.Cost
	}
	for _, row := range weekly {
		entry(row.Project).Series[row.Bin-1] = row.Cost
	}
	projects, err := s.store.Projects(ctx, schemas.ProjectsParams{Organization: f.organization, Whole: true, Paths: []string{}, Projects: []int64{}})
	if err != nil {
		return nil, fmt.Errorf("list the projects: %w", err)
	}
	var listed []schemas.ProjectsRow
	for _, row := range projects {
		if rows[row.Project.ID] != nil {
			listed = append(listed, row)
		}
	}
	spent, err := s.spending(ctx, viewer, chosen.tree, listed)
	if err != nil {
		return nil, err
	}
	list := make([]models.Spending, 0, len(listed)+1)
	for _, row := range listed {
		item := *rows[row.Project.ID]
		item.Project = new(choice(row, chosen.tree))
		if value, visible := spent[row.Project.ID]; visible {
			item.Spent, item.Budget = &value, row.Project.Budget
			item.Over = row.Project.Budget != nil && value > *row.Project.Budget
		}
		list = append(list, item)
	}
	slices.SortStableFunc(list, func(a, b models.Spending) int { return cmp.Compare(b.Cost, a.Cost) })
	if none != nil {
		list = append(list, *none)
	}
	return list, nil
}

func (s *Services) labels(ctx context.Context, f frame) ([]models.Label, error) {
	keys := []string{}
	for _, label := range domain.Catalog.Labels {
		if label.Rules {
			keys = append(keys, label.Key)
		}
	}
	rows, err := s.store.LabelTotals(ctx, schemas.LabelTotalsParams{Keys: keys, Organization: f.organization, Members: f.people, Filtered: f.filtered, Project: f.project,
		Since: f.period.Since(f.location), Until: f.period.Until(f.location)})
	if err != nil {
		return nil, fmt.Errorf("sum the usage by label: %w", err)
	}
	list := make([]models.Label, 0, len(rows))
	for _, row := range rows {
		list = append(list, models.Label{Key: row.Key, Value: row.Value, Users: row.Users, Turns: row.Turns, Tokens: row.Tokens, Cost: row.Cost})
	}
	return list, nil
}

func (w *window) add(row schemas.TotalsRow) {
	w.turns += row.Turns
	w.sessions += row.Sessions
	w.days += row.Days
	w.input += row.Input
	w.output += row.Output
	w.cacheRead += row.CacheRead
	w.cacheWrite += row.CacheWrite
	w.interruptions += row.Interruptions
	w.subagents += row.Subagents
	w.cost += row.Cost
}

func split(rows []schemas.TotalsRow, bounds []time.Time) []window {
	windows := make([]window, len(bounds)-1)
	for _, row := range rows {
		windows[row.Bin-1].add(row)
	}
	return windows
}

func (r roster) windows(rows []schemas.TotalsRow, bounds []time.Time, now time.Time) []window {
	windows := split(rows, bounds)
	for i := range windows {
		windows[i].seats = int64(len(r.seats))
		windows[i].covered = int64(len(r.holders(earliest(now, bounds[i+1]))))
	}
	for _, row := range rows {
		current := &windows[row.Bin-1]
		current.users++
		if r.seats[row.Member] {
			current.engaged++
		}
		if span, found := r.spans[row.Member]; found && !span.First.Before(bounds[row.Bin-1]) {
			current.newcomers++
		}
	}
	return windows
}

func (r roster) holders(moment time.Time) map[string]bool {
	bound := map[string]bool{}
	for _, token := range r.issued {
		if r.seats[token.Member] && domain.Valid(token.Created, token.Revoked, moment) {
			bound[token.Member] = true
		}
	}
	return bound
}

func (r roster) funnel(turns map[string]int64, moment time.Time, share float64) models.Funnel {
	counts := make([]int64, 0, len(turns))
	for _, value := range turns {
		counts = append(counts, value)
	}
	heavy := domain.Heavy(counts, share)
	bound := r.holders(moment)
	funnel := models.Funnel{Seats: int64(len(r.seats)), Bound: int64(len(bound))}
	for member := range bound {
		if value, used := turns[member]; used {
			funnel.Active++
			if heavy(value) {
				funnel.Heavy++
			}
		}
	}
	return funnel
}

func figures(names []string, current, previous window, weeks []window) []models.Figure {
	list := make([]models.Figure, 0, len(names))
	for _, name := range names {
		measure := measures[name]
		figure := models.Figure{Name: name, Value: measure(current), Previous: measure(previous), Series: make([]*float64, 0, len(weeks))}
		for _, week := range weeks {
			figure.Series = append(figure.Series, measure(week))
		}
		list = append(list, figure)
	}
	return list
}

func amount(value int64) *float64 {
	number := float64(value)
	return &number
}

func ratio(numerator, denominator int64) *float64 {
	return domain.Ratio(float64(numerator), float64(denominator))
}

func count(table map[string]map[string]int64, name, member string, value int64) {
	if table[name] == nil {
		table[name] = map[string]int64{}
	}
	table[name][member] += value
}

func rank(current, previous map[string]map[string]int64) []models.Rank {
	list := make([]models.Rank, 0, len(current))
	for name, users := range current {
		item := models.Rank{Name: name, Users: int64(len(users))}
		for _, value := range users {
			item.Count += value
		}
		for _, value := range previous[name] {
			item.Previous += value
		}
		list = append(list, item)
	}
	slices.SortFunc(list, func(a, b models.Rank) int { return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Name, b.Name)) })
	return list[:min(len(list), domain.TopLimit)]
}

func buckets(values, bounds []int64) []models.Bucket {
	list := make([]models.Bucket, len(bounds))
	for i, from := range bounds {
		list[i].From = from
		if i+1 < len(bounds) {
			to := bounds[i+1] - 1
			list[i].To = &to
		}
	}
	for _, value := range values {
		if index := domain.Bucket(value, bounds); index >= 0 {
			list[index].Count++
		}
	}
	return list
}

func tools(rows []schemas.CategoriesRow) []models.Category {
	list := make([]models.Category, 0, len(rows))
	for _, row := range rows {
		item := models.Category{Category: string(row.Category), Calls: row.Calls, Failures: row.Failures}
		if row.Timed > 0 {
			median, p90 := row.Median, row.P90
			item.Median, item.P90 = &median, &p90
		}
		list = append(list, item)
	}
	return list
}

func shelves(rows []schemas.FoldersRow) []models.Folder {
	list := make([]models.Folder, 0, len(rows))
	for _, row := range rows {
		list = append(list, models.Folder{Folder: optional(row.Folder), Turns: row.Turns})
	}
	return list
}

func days(turns map[time.Time]int64, year domain.Period, today time.Time) []models.Day {
	list := make([]models.Day, 0, year.Days)
	for _, day := range year.Dates() {
		if day.After(today) {
			list = append(list, models.Day{Date: day.Format(time.DateOnly)})
			continue
		}
		list = append(list, moment(turns, day))
	}
	return list
}

func moment(turns map[time.Time]int64, day time.Time) models.Day {
	count, average := turns[day], domain.Moving(turns, day)
	return models.Day{Date: day.Format(time.DateOnly), Turns: &count, Average: &average}
}

func records(turns map[time.Time]int64, year domain.Period, today time.Time, used *favorites) models.Records {
	streaks := domain.Streak(turns, year, today)
	result := models.Records{Current: int64(streaks.Current), Longest: int64(streaks.Longest)}
	if day, most := domain.Busiest(turns, year, today); most > 0 {
		busiest := moment(turns, day)
		result.Busiest = &busiest
	}
	if used != nil && len(used.skills) > 0 {
		result.Skill = &used.skills[0]
	}
	return result
}

func seated(person schemas.RosterRow) bool {
	return person.Status == schemas.StatusActive && person.Account != schemas.AccountNone
}

func (f *favorites) add(category string, target *string, calls int64) {
	if target == nil {
		return
	}
	switch category {
	case categorySkill:
		f.skills = tally(f.skills, *target, calls)
	case categoryMCP:
		f.connectors = tally(f.connectors, *target, calls)
	}
}

func (f *favorites) sort() {
	order := func(a, b models.Use) int { return cmp.Or(cmp.Compare(b.Calls, a.Calls), cmp.Compare(a.Name, b.Name)) }
	slices.SortFunc(f.skills, order)
	slices.SortFunc(f.connectors, order)
}

func tally(uses []models.Use, name string, calls int64) []models.Use {
	if index := slices.IndexFunc(uses, func(use models.Use) bool { return use.Name == name }); index >= 0 {
		uses[index].Calls += calls
		return uses
	}
	return append(uses, models.Use{Name: name, Calls: calls})
}

func names(uses []models.Use) []string {
	list := make([]string, 0, domain.Favorites)
	for _, use := range uses[:min(len(uses), domain.Favorites)] {
		list = append(list, use.Name)
	}
	return list
}

func earliest(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}
