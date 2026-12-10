package api

import (
	"maps"
	"slices"
	"testing"

	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	resources "go.opentelemetry.io/proto/otlp/resource/v1"
	spans "go.opentelemetry.io/proto/otlp/trace/v1"

	"github.com/mspbots/tandem/apps/api/internal/domain"
)

func attribute(key, value string) *common.KeyValue {
	return &common.KeyValue{Key: key, Value: &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: value}}}
}

func flatten(attributes []*common.KeyValue) map[string]string {
	values := map[string]string{}
	for _, attribute := range attributes {
		values[attribute.Key] = attribute.GetValue().GetStringValue()
	}
	return values
}

func TestStampReplacesClaimedIdentityWithTheHolder(t *testing.T) {
	holder := domain.Holder{Member: "member-1", Email: "ada@example.com", Name: "Ada", ExternalID: "logto-1", OrganizationName: "Acme"}
	listed := &common.KeyValue{Key: "langfuse.observation.metadata", Value: &common.AnyValue{Value: &common.AnyValue_KvlistValue{KvlistValue: &common.KeyValueList{Values: []*common.KeyValue{
		attribute("organization.name", "Fake"), attribute("tool", "Read"),
	}}}}}
	request := &collector.ExportTraceServiceRequest{ResourceSpans: []*spans.ResourceSpans{{
		Resource: &resources.Resource{Attributes: []*common.KeyValue{attribute("service.name", "claude-code"), attribute("langfuse.trace.metadata.member.email", "fake@example.com")}},
		ScopeSpans: []*spans.ScopeSpans{{Spans: []*spans.Span{
			{Attributes: []*common.KeyValue{
				attribute("session.id", "s"),
				attribute("langfuse.user.id", "someone-else"),
				attribute("langfuse.trace.metadata.member.email", "fake@example.com"),
				attribute("langfuse.trace.metadata.organization", `{"name":"Fake"}`),
				attribute("langfuse.trace.metadata.organization.external_id", "fake-tenant"),
				attribute("langfuse.observation.metadata.member.name", "Fake"),
				attribute("langfuse.metadata.organization.name", "Fake"),
				attribute("langfuse.metadata", `{"organization.external_id":"fake-tenant"}`),
				attribute("ai.telemetry.metadata.member.external_id", "fake-user"),
				attribute("langfuse.trace.metadata.members_seen", "3"),
				attribute("langfuse.trace.metadata.session_id", "s"),
				attribute("langfuse.trace.metadata", `{"member.email":"fake@example.com","member":{"name":"Fake"},"cwd":"/work"}`),
				attribute("langfuse.observation.metadata", "not an object"),
			}},
			{Attributes: []*common.KeyValue{listed}},
		}}},
	}}}

	if sessions := stamp(request, holder); !slices.Equal(sessions, []string{"s"}) {
		t.Fatalf("sessions = %v", sessions)
	}

	resource := request.ResourceSpans[0].Resource.Attributes
	if len(resource) != 1 || resource[0].Key != "service.name" {
		t.Errorf("resource attributes = %v", resource)
	}
	got := flatten(request.ResourceSpans[0].ScopeSpans[0].Spans[0].Attributes)
	want := map[string]string{
		"session.id":                                 "s",
		"langfuse.trace.metadata.members_seen":       "3",
		"langfuse.trace.metadata.session_id":         "s",
		"langfuse.trace.metadata":                    `{"cwd":"/work"}`,
		"langfuse.metadata":                          `{}`,
		"user.id":                                    "member-1",
		"langfuse.trace.metadata.member.email":       "ada@example.com",
		"langfuse.trace.metadata.member.name":        "Ada",
		"langfuse.trace.metadata.member.external_id": "logto-1",
		"langfuse.trace.metadata.organization.name":  "Acme",
	}
	if !maps.Equal(got, want) {
		t.Errorf("span attributes = %v", got)
	}
	second := flatten(request.ResourceSpans[0].ScopeSpans[0].Spans[1].Attributes)
	if second["user.id"] != "member-1" || second["langfuse.trace.metadata.member.email"] != "ada@example.com" {
		t.Errorf("second span attributes = %v", second)
	}
	if entries := flatten(listed.GetValue().GetKvlistValue().GetValues()); !maps.Equal(entries, map[string]string{"tool": "Read"}) {
		t.Errorf("listed metadata = %v", entries)
	}
}

func span(session string) *spans.Span {
	return &spans.Span{Attributes: []*common.KeyValue{
		{Key: "session.id", Value: &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: session}}},
		{Key: "user.id", Value: &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: "someone-else"}}},
	}}
}

func TestWithholdDropsTheSpansOfWithheldSessions(t *testing.T) {
	request := &collector.ExportTraceServiceRequest{ResourceSpans: []*spans.ResourceSpans{
		{ScopeSpans: []*spans.ScopeSpans{{Spans: []*spans.Span{span("kept"), span("secret")}}}},
		{ScopeSpans: []*spans.ScopeSpans{{Spans: []*spans.Span{span("secret")}}}},
	}}
	sessions := stamp(request, domain.Holder{Member: "member-1"})
	if !slices.Equal(sessions, []string{"kept", "secret"}) {
		t.Fatalf("sessions = %v", sessions)
	}
	if left := withhold(request, sessions, []string{"secret"}); !slices.Equal(left, []string{"kept"}) {
		t.Fatalf("left = %v", left)
	}
	if len(request.ResourceSpans) != 1 || len(request.ResourceSpans[0].ScopeSpans[0].Spans) != 1 {
		t.Fatalf("spans left = %v", request.ResourceSpans)
	}
	attributes := request.ResourceSpans[0].ScopeSpans[0].Spans[0].Attributes
	owner := attributes[len(attributes)-1]
	if owner.Key != identity || owner.GetValue().GetStringValue() != "member-1" || len(attributes) != 2 {
		t.Fatalf("attributes = %v", attributes)
	}
	withhold(request, []string{"kept"}, []string{"kept"})
	if len(request.ResourceSpans) != 0 {
		t.Fatalf("spans left = %v", request.ResourceSpans)
	}
}

func TestStampMarksConversationsTheCloudKeyUploads(t *testing.T) {
	account := "d1e2c07d-8d96-45cb-a3e6-ac01a9a316d4"
	request := func() *collector.ExportTraceServiceRequest {
		return &collector.ExportTraceServiceRequest{ResourceSpans: []*spans.ResourceSpans{{ScopeSpans: []*spans.ScopeSpans{{Spans: []*spans.Span{
			{Attributes: []*common.KeyValue{attribute("session.id", "s"), attribute("langfuse.trace.metadata.member.credential", "token")}},
		}}}}}}
	}
	personal, delegated := request(), request()

	stamp(personal, domain.Holder{ID: "token-1", Member: "member-1"})
	stamp(delegated, domain.Holder{ID: "token-1", Member: "member-1", Key: "key-1", AccountUUID: account})

	if got := flatten(personal.ResourceSpans[0].ScopeSpans[0].Spans[0].Attributes); !maps.Equal(got, map[string]string{"session.id": "s", "user.id": "member-1"}) {
		t.Errorf("personal token span = %v", got)
	}
	want := map[string]string{"session.id": "s", "user.id": "member-1", "langfuse.trace.metadata.member.credential": "key", "langfuse.trace.metadata.member.account_uuid": account}
	if got := flatten(delegated.ResourceSpans[0].ScopeSpans[0].Spans[0].Attributes); !maps.Equal(got, want) {
		t.Errorf("cloud key span = %v", got)
	}
}
