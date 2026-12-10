package services

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mspbots/tandem/apps/api/internal/domain"
	"github.com/mspbots/tandem/apps/api/internal/models"
	"github.com/mspbots/tandem/apps/api/internal/repositories"
	"github.com/mspbots/tandem/apps/api/internal/schemas"
)

const (
	retention = 90 * 24 * time.Hour
	clipped   = 300
)

var (
	salient = []string{"file_path", "command", "pattern", "query", "url", "skill", "path", "notebook_path", "description", "prompt"}
)

type sight struct {
	member  schemas.MemberRow
	whole   bool
	turns   map[string]bool
	runtime string
}

func (v sight) sees(session string, turn int) bool {
	return v.whole || v.turns[domain.TurnID(session, turn)]
}

func (s *Services) look(ctx context.Context, viewer domain.Viewer, who schemas.MemberParams, session string, since time.Time) (sight, error) {
	coverage, err := s.scope(ctx, viewer, domain.ConversationsRead)
	if err != nil {
		return sight{}, err
	}
	who.Organization = viewer.Organization
	member, err := s.store.Member(ctx, who)
	if repositories.Missing(err) {
		return sight{}, domain.Missing("The member is not in this organization")
	}
	if err != nil {
		return sight{}, fmt.Errorf("find the member: %w", err)
	}
	view := sight{member: member, whole: coverage.Covers(memberTarget(member)), turns: map[string]bool{}}
	if view.whole {
		return view, nil
	}
	rows, err := s.store.Attributions(ctx, schemas.AttributionsParams{Organization: viewer.Organization, Member: member.Member.ID, Session: optional(session), Since: since})
	if err != nil {
		return view, fmt.Errorf("find the projects of the turns of %s: %w", member.Member.Email, err)
	}
	for _, row := range rows {
		if row.Project != nil && coverage.Covers(domain.ProjectTarget(*row.Project, row.Path)) {
			view.turns[domain.TurnID(row.Session, int(row.Number))] = true
		}
	}
	return view, nil
}

func (s *Services) ConversationMembers(ctx context.Context, viewer domain.Viewer, in models.ReviewablesInput) (models.Page[models.Person], error) {
	return personCatalog.browse(ctx, s, browsing{viewer: viewer, input: in, action: "tandem.conversations.export"}, func() ([]models.Person, error) {
		coverage, err := s.scope(ctx, viewer, domain.ConversationsRead)
		if err != nil {
			return nil, err
		}
		rows, err := s.store.Viewable(ctx, schemas.ViewableParams{Organization: viewer.Organization, Whole: coverage.Whole, Paths: coverage.Paths(), Members: coverage.People(), Projects: coverage.Identifiers()})
		if err != nil {
			return nil, fmt.Errorf("list the members whose conversations you can read: %w", err)
		}
		tree, err := s.tree(ctx, viewer.Organization)
		if err != nil {
			return nil, err
		}
		list := make([]models.Person, 0, len(rows))
		for _, row := range rows {
			list = append(list, models.Person{ID: row.ID, Email: row.Email, Name: row.Name, Unit: slugs(tree, row.Unit)})
		}
		return list, nil
	})
}

func (s *Services) Conversations(ctx context.Context, viewer domain.Viewer, in models.ConversationsInput) (models.Page[models.Conversation], error) {
	coverage, err := s.scope(ctx, viewer, domain.ConversationsRead)
	if err != nil {
		return models.Page[models.Conversation]{}, err
	}
	w, err := paging(in)
	if err != nil {
		return models.Page[models.Conversation]{}, err
	}
	for _, member := range in.Member {
		if !domain.ValidID(member) {
			return models.Page[models.Conversation]{}, domain.Invalid(fmt.Sprintf("%q is not a member ID", member))
		}
	}
	filter := schemas.CountConversationsParams{
		Organization: viewer.Organization,
		Since:        s.now().Add(-time.Duration(in.Days) * 24 * time.Hour),
		Whole:        coverage.Whole,
		Paths:        coverage.Paths(),
		Members:      coverage.People(),
		Projects:     coverage.Identifiers(),
		People:       some(in.Member),
		Slugs:        some(in.Project),
		Pattern:      like(in.Q),
	}
	rows, err := s.store.Conversations(ctx, schemas.ConversationsParams{
		Organization: filter.Organization, Since: filter.Since, Whole: filter.Whole, Paths: filter.Paths, Members: filter.Members, Projects: filter.Projects,
		People: filter.People, Slugs: filter.Slugs, Pattern: filter.Pattern, Sort: in.Sort, Skip: w.offset, Size: w.limit,
	})
	if err != nil {
		return models.Page[models.Conversation]{}, fmt.Errorf("list the conversations: %w", err)
	}
	total, err := s.store.CountConversations(ctx, filter)
	if err != nil {
		return models.Page[models.Conversation]{}, fmt.Errorf("count the conversations: %w", err)
	}
	counts, err := s.store.ConversationFacets(ctx, schemas.ConversationFacetsParams{
		Organization: filter.Organization, Since: filter.Since, Whole: filter.Whole, Paths: filter.Paths, Members: filter.Members, Projects: filter.Projects,
		People: filter.People, Pattern: filter.Pattern,
	})
	if err != nil {
		return models.Page[models.Conversation]{}, fmt.Errorf("count the conversations by project: %w", err)
	}
	items := make([]models.Conversation, 0, len(rows))
	for _, row := range rows {
		items = append(items, models.Conversation{
			Session: row.ID, Member: row.Member, Name: row.Name, Email: row.Email, Folder: optional(row.Folder), Projects: row.Projects, Started: row.Started,
			Duration: int64(row.Ended.Sub(row.Started).Seconds()), Turns: row.Turns, Tokens: row.Tokens, Cost: row.Cost, Content: row.Content, Runtime: row.Runtime,
		})
	}
	facets := grouped(in, counts, func(row schemas.ConversationFacetsRow) (string, string, int64) {
		return row.Field, row.Value, row.Count
	})
	return paged(w, items, total, facets), s.exported(ctx, audit{organization: viewer.Organization, actor: viewer, action: "tandem.conversations.export"}, w, len(items))
}

func (s *Services) Captured(ctx context.Context, holder domain.Holder, sessions []string) error {
	if len(sessions) == 0 {
		return nil
	}
	return s.store.MarkContent(ctx, schemas.MarkContentParams{Organization: holder.Organization, Member: holder.Member, Sessions: sessions})
}

func (s *Services) owner(ctx context.Context, viewer domain.Viewer, session string, since time.Time) (sight, error) {
	if err := admitted(viewer); err != nil {
		return sight{}, err
	}
	row, err := s.store.Conversation(ctx, schemas.ConversationParams{Organization: viewer.Organization, ID: session})
	if repositories.Missing(err) {
		return sight{}, domain.Missing("Conversation not found")
	}
	if err != nil {
		return sight{}, fmt.Errorf("find the session: %w", err)
	}
	view, err := s.look(ctx, viewer, schemas.MemberParams{ID: &row.Member}, session, since)
	view.runtime = row.Runtime
	return view, err
}

func (s *Services) Transcript(ctx context.Context, viewer domain.Viewer, in models.SessionPath) (models.Transcript, error) {
	to := s.now()
	from := to.Add(-retention)
	view, err := s.owner(ctx, viewer, in.Session, from)
	if err != nil {
		return models.Transcript{}, err
	}
	if !view.whole && len(view.turns) == 0 {
		return models.Transcript{}, domain.Denial{Permission: domain.ConversationsRead}
	}
	roots, err := s.archive.Observations(ctx, domain.Query{From: from, To: to, Session: in.Session, Root: true, Fields: []string{"core", "basic", "io", "metadata"}, Expand: []string{"project", "turn_number"}})
	if err != nil {
		return models.Transcript{}, err
	}
	roots = slices.DeleteFunc(roots, func(root domain.Observation) bool {
		return !view.sees(root.Session, number(root.Metadata["turn_number"]))
	})
	var tools, generations []domain.Observation
	if len(roots) > 0 {
		start, end := extent(roots, to)
		if tools, err = s.archive.Observations(ctx, domain.Query{From: start, To: end, Session: in.Session, Type: "TOOL", Fields: []string{"core", "basic", "io"}}); err != nil {
			return models.Transcript{}, err
		}
		if generations, err = s.archive.Observations(ctx, domain.Query{From: start, To: end, Session: in.Session, Type: "GENERATION", Fields: []string{"core", "basic", "usage"}}); err != nil {
			return models.Transcript{}, err
		}
	}
	turns := make([]int, 0, len(roots))
	for _, root := range roots {
		turns = append(turns, number(root.Metadata["turn_number"]))
	}
	email := view.member.Member.Email
	if err := s.view(ctx, viewer, view.member.Member.ID, map[string]any{"session": in.Session, "turns": turns}); err != nil {
		return models.Transcript{}, err
	}
	return models.Transcript{Member: view.member.Member.ID, Email: email, Name: view.member.Member.Name, Session: in.Session, Folder: folder(roots), Runtime: view.runtime, Turns: transcript(roots, tools, generations)}, nil
}

func (s *Services) Thinking(ctx context.Context, viewer domain.Viewer, in models.TurnPath) ([]string, error) {
	trace := domain.Trace(in.Session, in.Turn)
	to := s.now()
	from := to.Add(-retention)
	view, err := s.owner(ctx, viewer, in.Session, from)
	if err != nil {
		return nil, err
	}
	if !view.sees(in.Session, in.Turn) {
		return nil, domain.Denial{Permission: domain.ConversationsRead}
	}
	roots, err := s.archive.Observations(ctx, domain.Query{From: from, To: to, Trace: trace, Root: true, Fields: []string{"core", "basic"}})
	if err != nil {
		return nil, err
	}
	if len(roots) == 0 {
		return nil, domain.Missing("Turn not found")
	}
	start, end := extent(roots[:1], to)
	generations, err := s.archive.Observations(ctx, domain.Query{From: start, To: end, Trace: trace, Type: "GENERATION", Fields: []string{"core", "basic", "io"}})
	if err != nil {
		return nil, err
	}
	if err := s.view(ctx, viewer, view.member.Member.ID, map[string]any{"session": in.Session, "turn": in.Turn}); err != nil {
		return nil, err
	}
	return reasoning(roots[0].ID, generations), nil
}

func transcript(roots, tools, generations []domain.Observation) []models.Turn {
	calls := map[string][]domain.Observation{}
	for _, tool := range tools {
		calls[tool.Trace] = append(calls[tool.Trace], tool)
	}
	spent := map[string]int64{}
	for _, generation := range generations {
		spent[generation.Trace] += usage(generation.Usage)
	}
	turns := make([]models.Turn, 0, len(roots))
	for _, root := range roots {
		group := calls[root.Trace]
		slices.SortFunc(group, chronological)
		turn := models.Turn{
			Number:  number(root.Metadata["turn_number"]),
			Started: root.Start,
			Ended:   finish(root),
			State:   state(root.Level),
			Prompt:  content(root.Input),
			Answer:  content(root.Output),
			Tokens:  spent[root.Trace],
			Calls:   make([]models.Call, 0, len(group)),
		}
		for _, tool := range group {
			turn.Calls = append(turn.Calls, models.Call{Tool: strings.TrimPrefix(tool.Name, "Tool: "), Summary: summary(tool.Input), Input: display(tool.Input), Output: display(tool.Output),
				OK: tool.Level != "ERROR", Started: tool.Start})
		}
		turns = append(turns, turn)
	}
	slices.SortFunc(turns, func(a, b models.Turn) int {
		return cmp.Or(cmp.Compare(a.Number, b.Number), a.Started.Compare(b.Started))
	})
	return turns
}

func reasoning(root string, generations []domain.Observation) []string {
	slices.SortFunc(generations, chronological)
	thinking := []string{}
	for _, generation := range generations {
		if generation.Parent != root {
			continue
		}
		output, _ := parse(generation.Output).(map[string]any)
		parts, _ := output["thinking"].([]any)
		for _, part := range parts {
			if block, ok := part.(map[string]any); ok {
				if value, ok := block["content"].(string); ok && value != "" {
					thinking = append(thinking, value)
				}
			}
		}
	}
	return thinking
}

func folder(roots []domain.Observation) *string {
	for _, root := range roots {
		if value := text(root.Metadata["project"]); value != nil {
			return value
		}
	}
	return nil
}

func parse(raw json.RawMessage) any {
	var value any
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return nil
	}
	if encoded, ok := value.(string); ok {
		var inner any
		if json.Unmarshal([]byte(encoded), &inner) == nil {
			if _, structured := inner.(map[string]any); structured {
				return inner
			}
		}
		return encoded
	}
	return value
}

func content(raw json.RawMessage) string {
	switch value := parse(raw).(type) {
	case string:
		return value
	case map[string]any:
		return join(value["content"])
	}
	return ""
}

func join(value any) string {
	switch value := value.(type) {
	case string:
		return value
	case []any:
		parts := make([]string, 0, len(value))
		for _, item := range value {
			switch item := item.(type) {
			case string:
				parts = append(parts, item)
			case map[string]any:
				if piece, ok := item["text"].(string); ok {
					parts = append(parts, piece)
				}
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

func summary(raw json.RawMessage) string {
	value := parse(raw)
	if fields, ok := value.(map[string]any); ok {
		for _, key := range salient {
			if piece, ok := fields[key].(string); ok && piece != "" {
				return clip(piece)
			}
		}
	}
	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return clip(value)
	default:
		encoded, _ := json.Marshal(value)
		return clip(string(encoded))
	}
}

func display(raw json.RawMessage) string {
	switch value := parse(raw).(type) {
	case nil:
		return ""
	case string:
		return value
	default:
		encoded, _ := json.MarshalIndent(value, "", "  ")
		return string(encoded)
	}
}

func clip(value string) string {
	if utf8.RuneCountInString(value) <= clipped {
		return value
	}
	return string([]rune(value)[:clipped]) + "…"
}

func text(value any) *string {
	if piece, ok := value.(string); ok && piece != "" {
		return &piece
	}
	return nil
}

func number(value any) int {
	switch value := value.(type) {
	case float64:
		return int(value)
	case string:
		parsed, _ := strconv.Atoi(value)
		return parsed
	}
	return 0
}

func state(level string) string {
	switch level {
	case "ERROR":
		return "failed"
	case "WARNING":
		return "interrupted"
	}
	return "done"
}

func usage(details map[string]int64) int64 {
	if total, ok := details["total"]; ok {
		return total
	}
	var sum int64
	for _, value := range details {
		sum += value
	}
	return sum
}

func finish(observation domain.Observation) time.Time {
	if observation.End != nil {
		return *observation.End
	}
	return observation.Start
}

func chronological(a, b domain.Observation) int {
	return a.Start.Compare(b.Start)
}

func (s *Services) view(ctx context.Context, viewer domain.Viewer, member string, details map[string]any) error {
	return record(ctx, s.store, audit{organization: viewer.Organization, actor: viewer, action: domain.ConversationsRead, kind: "member", target: member, details: details})
}

func extent(roots []domain.Observation, now time.Time) (time.Time, time.Time) {
	start, end := now, roots[0].Start
	for _, root := range roots {
		finish := now
		if root.End != nil {
			finish = *root.End
		}
		if root.Start.Before(start) {
			start = root.Start
		}
		if finish.After(end) {
			end = finish
		}
	}
	return start.Add(-time.Minute), end.Add(time.Minute)
}

var personCatalog = catalog[models.Person]{
	key: func(p models.Person) string { return p.ID },
	sorts: map[string]func(models.Person) any{
		"name":  func(p models.Person) any { return p.Name },
		"email": func(p models.Person) any { return p.Email },
	},
	filters: map[string]func(models.Person) []string{
		"unit": func(p models.Person) []string { return ancestry(p.Unit) },
	},
	search: []func(models.Person) string{
		func(p models.Person) string { return p.Name },
		func(p models.Person) string { return p.Email },
	},
}

func (s *Services) DeleteSession(ctx context.Context, viewer domain.Viewer, in models.SessionPath) error {
	if err := admitted(viewer); err != nil {
		return err
	}
	session, err := s.store.Conversation(ctx, schemas.ConversationParams{Organization: viewer.Organization, ID: in.Session})
	if repositories.Missing(err) {
		return domain.Missing("Session not found")
	}
	if err != nil {
		return fmt.Errorf("find the session: %w", err)
	}
	member := session.Member
	owner, err := s.member(ctx, viewer.Organization, member)
	if err != nil {
		return err
	}
	if err := s.can(ctx, viewer, domain.SessionsDelete, memberTarget(owner)); err != nil {
		return err
	}
	turns, err := s.store.Attributions(ctx, schemas.AttributionsParams{Organization: viewer.Organization, Member: member, Session: &in.Session, Since: time.Unix(0, 0).UTC()})
	if err != nil {
		return fmt.Errorf("list the turns of the session: %w", err)
	}
	traces := make([]string, 0, len(turns))
	for _, turn := range turns {
		traces = append(traces, domain.Trace(in.Session, int(turn.Number)))
	}
	if len(traces) > 0 {
		if err := s.archive.Delete(ctx, traces); err != nil {
			return err
		}
	}
	return s.store.Transact(ctx, func(q schemas.Querier) error {
		scope := schemas.DeleteTurnsParams{Organization: viewer.Organization, Member: member, Session: &in.Session}
		removed, err := q.DeleteTurns(ctx, scope)
		if err != nil {
			return err
		}
		if _, err := q.DeleteSessionEvents(ctx, schemas.DeleteSessionEventsParams(scope)); err != nil {
			return err
		}
		if _, err := q.DeleteSessions(ctx, schemas.DeleteSessionsParams(scope)); err != nil {
			return err
		}
		return record(ctx, q, audit{organization: viewer.Organization, actor: viewer, action: domain.SessionsDelete, kind: "member", target: member, details: map[string]any{"session": in.Session, "turns": removed, "traces": len(traces)}})
	})
}
