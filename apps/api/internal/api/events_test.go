package api

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mspbots/tandem/apps/api/internal/models"
)

func TestTriageChecksTheEffort(t *testing.T) {
	registry := huma.NewMapRegistry("#/components/schemas/", huma.DefaultSchemaNamer)
	h := &handlers{registry: registry, events: map[string]*huma.Schema{"turn": registry.Schema(reflect.TypeFor[models.TurnEvent](), false, "")}}
	started := time.Now().UTC().Format(time.RFC3339)
	turn := func(number int, effort string) models.Event {
		extra := ""
		if effort != "" {
			extra = fmt.Sprintf(`,"effort":%q`, effort)
		}
		return models.Event{RawMessage: json.RawMessage(fmt.Sprintf(`{"type":"turn","event_id":"s:%d","session_id":"s","turn":%d,"started_at":%q,"usage":[],"tools":[]%s}`, number, number, started, extra))}
	}

	events, rejected := h.triage([]models.Event{turn(1, "max"), turn(2, ""), turn(3, "extreme")})

	efforts := make([]string, 0, len(events.Turns))
	for _, event := range events.Turns {
		efforts = append(efforts, event.Effort)
	}
	if !slices.Equal(efforts, []string{"max", ""}) {
		t.Errorf("accepted efforts %q", efforts)
	}
	if !slices.Equal(rejected, []models.Rejection{models.Reject("s:3", "effort")}) {
		t.Errorf("rejected %+v", rejected)
	}
}

func TestTriageChecksTheModelOfTheEffort(t *testing.T) {
	registry := huma.NewMapRegistry("#/components/schemas/", huma.DefaultSchemaNamer)
	h := &handlers{registry: registry, events: map[string]*huma.Schema{"turn": registry.Schema(reflect.TypeFor[models.TurnEvent](), false, "")}}
	started := time.Now().UTC().Format(time.RFC3339)
	turn := func(number int, model string) models.Event {
		return models.Event{RawMessage: json.RawMessage(fmt.Sprintf(`{"type":"turn","event_id":"s:%d","session_id":"s","turn":%d,"started_at":%q,"usage":[],"tools":[],"effort":"high","model":%q}`, number, number, started, model))}
	}

	events, rejected := h.triage([]models.Event{turn(1, "claude-opus-5-5"), turn(2, strings.Repeat("m", 65))})

	if len(events.Turns) != 1 || events.Turns[0].Model != "claude-opus-5-5" {
		t.Errorf("accepted %+v", events.Turns)
	}
	if !slices.Equal(rejected, []models.Rejection{models.Reject("s:2", "model")}) {
		t.Errorf("rejected %+v", rejected)
	}
}

func TestTriageKeepsTheSourceLabels(t *testing.T) {
	registry := huma.NewMapRegistry("#/components/schemas/", huma.DefaultSchemaNamer)
	h := &handlers{registry: registry, events: map[string]*huma.Schema{"turn": registry.Schema(reflect.TypeFor[models.TurnEvent](), false, "")}}
	started := time.Now().UTC().Format(time.RFC3339)
	turn := func(number int, runtime string) models.Event {
		return models.Event{RawMessage: json.RawMessage(fmt.Sprintf(`{"type":"turn","event_id":"s:%d","session_id":"s","turn":%d,"started_at":%q,"usage":[],"tools":[],"labels":{"runtime":%q,"entrypoint":"remote_cowork","origin":"claude_ai_chat"}}`, number, number, started, runtime))}
	}

	events, rejected := h.triage([]models.Event{turn(1, "cloud"), turn(2, strings.Repeat("c", 17))})

	if len(events.Turns) != 1 || events.Turns[0].Labels["runtime"] != "cloud" || events.Turns[0].Labels["entrypoint"] != "remote_cowork" || events.Turns[0].Labels["origin"] != "claude_ai_chat" {
		t.Errorf("accepted %+v", events.Turns)
	}
	if !slices.Equal(rejected, []models.Rejection{models.Reject("s:2", "labels.runtime")}) {
		t.Errorf("rejected %+v", rejected)
	}
}
