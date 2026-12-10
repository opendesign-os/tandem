package services

import (
	"slices"

	"github.com/mspbots/tandem/apps/api/internal/domain"
	"github.com/mspbots/tandem/apps/api/internal/models"
)

func (s *Services) Registry() models.Registry {
	registry := models.Registry{}
	for _, p := range domain.Catalog.Permissions {
		registry.Permissions = append(registry.Permissions, models.Permission{Name: p.Name, Scopes: p.Scopes, Principals: p.Principals, Issuer: optional(domain.Catalog.Issuers[p.Name]), Lasting: slices.Contains(domain.Catalog.Lasting, p.Name)})
	}
	for _, r := range domain.Catalog.Roles {
		registry.Roles = append(registry.Roles, models.Preset{Slug: r.Slug, Permissions: r.Permissions, Implicit: r.Implicit})
	}
	for _, t := range domain.Catalog.Scopes {
		registry.Scopes = append(registry.Scopes, models.ScopeType{Name: t.Name, Object: optional(t.Object), Relative: t.Relative})
	}
	for _, t := range domain.Catalog.Settings {
		options := t.Options
		if options == nil {
			options = []string{}
		}
		registry.Settings = append(registry.Settings, models.SettingType{
			Key: t.Key, Category: t.Category, Type: t.Type, Default: t.Default, Minimum: t.Minimum, Maximum: t.Maximum, Exclusive: t.Exclusive, Options: options, Nodes: t.Nodes,
		})
	}
	for _, l := range domain.Catalog.Labels {
		registry.Labels = append(registry.Labels, models.LabelType{Key: l.Key, Source: l.Source, Length: l.Length, Rules: l.Rules})
	}
	return registry
}
