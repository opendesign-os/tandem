package services

import (
	"maps"
	"testing"

	"github.com/mspbots/tandem/apps/api/internal/domain"
	"github.com/mspbots/tandem/apps/api/internal/models"
)

func TestKeepMarksDelegatedEventsAsCloud(t *testing.T) {
	labels := models.Labels{domain.Runtime: "local", "entrypoint": "claude-desktop", "unknown": "dropped"}
	if kept := keep(domain.Holder{ID: "token"}, labels); !maps.Equal(kept, map[string]string{domain.Runtime: "local", "entrypoint": "claude-desktop"}) {
		t.Errorf("with a token kept %v", kept)
	}
	if kept := keep(domain.Holder{ID: "token", Key: "key"}, labels); !maps.Equal(kept, map[string]string{domain.Runtime: domain.RuntimeCloud, "entrypoint": "claude-desktop"}) {
		t.Errorf("with a key kept %v", kept)
	}
}
