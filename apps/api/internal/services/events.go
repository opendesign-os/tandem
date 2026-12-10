package services

import (
	"context"
	"fmt"
	"time"

	"github.com/mspbots/tandem/apps/api/internal/domain"
	"github.com/mspbots/tandem/apps/api/internal/models"
	"github.com/mspbots/tandem/apps/api/internal/schemas"
)

const (
	phaseStart = "start"
	phaseEnd   = "end"
)

type intake struct {
	usage   schemas.CreateUsageParams
	tools   schemas.CreateToolsParams
	pricing *domain.Pricing
}

func (s *Services) Ingest(ctx context.Context, holder domain.Holder, in models.Events) (models.Receipt, error) {
	now := s.now()
	exclusions, err := s.Excluding(ctx, holder)
	if err != nil {
		return models.Receipt{}, err
	}
	var receipt models.Receipt
	err = s.store.Transact(ctx, func(q schemas.Querier) error {
		receipt = models.Receipt{Rejected: []models.Rejection{}}
		stored := intake{usage: schemas.CreateUsageParams{Organization: holder.Organization}, tools: schemas.CreateToolsParams{Organization: holder.Organization}, pricing: s.pricing.Load()}
		for _, event := range in.Sessions {
			if field := sessionProblem(event, now); field != "" {
				receipt.Rejected = append(receipt.Rejected, models.Reject(event.Event, field))
				continue
			}
			labels := keep(holder, event.Labels)
			if exclusions.Match(labels) {
				receipt.Excluded++
				continue
			}
			session := schemas.SaveSessionParams{Organization: holder.Organization, ID: event.Session, Member: holder.Member, Labels: pack(labels)}
			if event.Phase == phaseStart {
				session.Started = &event.At
			}
			owned, err := q.SaveSession(ctx, session)
			if err != nil {
				return err
			}
			if owned == 0 {
				receipt.Rejected = append(receipt.Rejected, models.Reject(event.Event, "session_id"))
				continue
			}
			fresh, err := q.CreateSessionEvent(ctx, schemas.CreateSessionEventParams{Organization: holder.Organization, ID: event.Event})
			if err != nil {
				return err
			}
			if fresh == 0 {
				receipt.Duplicates++
				continue
			}
			if event.Phase == phaseEnd {
				if err := q.EndSession(ctx, schemas.EndSessionParams{Organization: holder.Organization, ID: event.Session, Ended: event.At}); err != nil {
					return err
				}
			}
			receipt.Accepted++
		}
		for _, event := range in.Turns {
			if field := turnProblem(event, now); field != "" {
				receipt.Rejected = append(receipt.Rejected, models.Reject(event.Event, field))
				continue
			}
			labels := keep(holder, event.Labels)
			if exclusions.Match(labels) {
				receipt.Excluded++
				continue
			}
			packed := pack(labels)
			owned, err := q.SaveSession(ctx, schemas.SaveSessionParams{
				Organization: holder.Organization,
				ID:           event.Session,
				Member:       holder.Member,
				Labels:       packed,
				Started:      &event.Started,
			})
			if err != nil {
				return err
			}
			if owned == 0 {
				receipt.Rejected = append(receipt.Rejected, models.Reject(event.Event, "session_id"))
				continue
			}
			fresh, err := q.CreateTurn(ctx, schemas.CreateTurnParams{
				Organization: holder.Organization,
				Session:      event.Session,
				Number:       event.Turn,
				Started:      event.Started,
				Interrupted:  event.Interrupted,
				Subagents:    event.Subagents,
				Effort:       event.Effort,
				Model:        event.Model,
				Labels:       packed,
				Token:        &holder.ID,
			})
			if err != nil {
				return err
			}
			if fresh == 0 {
				receipt.Duplicates++
				continue
			}
			stored.add(event)
			receipt.Accepted++
		}
		if len(stored.usage.Turns) > 0 {
			if err := q.CreateUsage(ctx, stored.usage); err != nil {
				return err
			}
		}
		if len(stored.tools.Turns) > 0 {
			return q.CreateTools(ctx, stored.tools)
		}
		return nil
	})
	if err != nil {
		return models.Receipt{}, fmt.Errorf("store the events: %w", err)
	}
	return receipt, nil
}

func keep(holder domain.Holder, labels models.Labels) map[string]string {
	kept := domain.Keep(labels)
	if holder.Delegated() {
		kept[domain.Runtime] = domain.RuntimeCloud
	}
	return kept
}

func (i *intake) add(event models.TurnEvent) {
	for _, usage := range event.Usage {
		cost := -1.0
		if rates, ok := i.pricing.Rates(usage.Model); ok {
			cost = rates.Cost(domain.Usage{Input: usage.Input, Output: usage.Output, CacheRead: usage.CacheRead, CacheWrite5m: usage.CacheWrite5m, CacheWrite1h: usage.CacheWrite1h})
		}
		i.usage.Sessions = append(i.usage.Sessions, event.Session)
		i.usage.Turns = append(i.usage.Turns, event.Turn)
		i.usage.Models = append(i.usage.Models, usage.Model)
		i.usage.Costs = append(i.usage.Costs, cost)
		i.usage.Inputs = append(i.usage.Inputs, usage.Input)
		i.usage.Outputs = append(i.usage.Outputs, usage.Output)
		i.usage.CacheReads = append(i.usage.CacheReads, usage.CacheRead)
		i.usage.CacheWrites5m = append(i.usage.CacheWrites5m, usage.CacheWrite5m)
		i.usage.CacheWrites1h = append(i.usage.CacheWrites1h, usage.CacheWrite1h)
	}
	var number int32
	for _, tool := range event.Tools {
		number++
		duration := int32(-1)
		if tool.Duration != nil {
			duration = *tool.Duration
		}
		i.tools.Sessions = append(i.tools.Sessions, event.Session)
		i.tools.Turns = append(i.tools.Turns, event.Turn)
		i.tools.Numbers = append(i.tools.Numbers, number)
		i.tools.Categories = append(i.tools.Categories, tool.Category)
		i.tools.Names = append(i.tools.Names, tool.Name)
		i.tools.Targets = append(i.tools.Targets, target(tool))
		i.tools.Oks = append(i.tools.Oks, tool.OK)
		i.tools.Durations = append(i.tools.Durations, duration)
	}
}

func target(tool models.Tool) string {
	switch tool.Category {
	case "mcp":
		return tool.Server
	case "skill":
		return tool.Skill
	}
	return ""
}

func turnProblem(event models.TurnEvent, now time.Time) string {
	seen := make(map[string]bool, len(event.Usage))
	for _, usage := range event.Usage {
		if seen[usage.Model] {
			return "usage.model"
		}
		seen[usage.Model] = true
	}
	switch {
	case event.Event != domain.TurnID(event.Session, int(event.Turn)):
		return "event_id"
	case !domain.Admissible(event.Started, now):
		return "started_at"
	}
	return ""
}

func sessionProblem(event models.SessionEvent, now time.Time) string {
	switch {
	case !domain.ValidSessionEvent(event.Event, event.Session, event.Phase):
		return "event_id"
	case !domain.Admissible(event.At, now):
		return "at"
	}
	return ""
}
