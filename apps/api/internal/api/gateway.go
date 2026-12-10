package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/http/httputil"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/httprate"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	spans "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/mspbots/tandem/apps/api/internal/domain"
	"github.com/mspbots/tandem/apps/api/internal/services"
)

const (
	traces   = "/api/public/otel/v1/traces"
	identity = "user.id"
	metadata = "langfuse.trace.metadata"
	prefix   = "/lf"
	timeout  = 30 * time.Second
	quota    = 120
)

var (
	containers = []string{metadata, "langfuse.observation.metadata", "langfuse.metadata", "ai.telemetry.metadata"}
	subjects   = []string{"member", "organization"}
)

var passages = []struct {
	method string
	path   *regexp.Regexp
}{
	{http.MethodPost, regexp.MustCompile(`^/api/public/otel/v1/traces$`)},
	{http.MethodPost, regexp.MustCompile(`^/api/public/media$`)},
	{http.MethodPatch, regexp.MustCompile(`^/api/public/media/[A-Za-z0-9_-]+$`)},
}

type gateway struct {
	services *services.Services
	limiter  *httprate.RateLimiter
	proxy    *httputil.ReverseProxy
}

func forward(upstream Upstream, s *services.Services) *gateway {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = timeout
	return &gateway{
		services: s,
		limiter:  httprate.NewRateLimiter(quota, time.Minute),
		proxy: &httputil.ReverseProxy{
			Transport: transport,
			Rewrite: func(request *httputil.ProxyRequest) {
				request.SetURL(upstream.URL)
				request.Out.Header.Set("Authorization", upstream.Authorization)
				request.Out.Header.Del("Cookie")
				if request.Out.Header.Get("X-Langfuse-Public-Key") != "" {
					request.Out.Header.Set("X-Langfuse-Public-Key", upstream.Public)
				}
			},
			ErrorHandler: fail,
		},
	}
}

func (g *gateway) identify(r *http.Request, user, secret string) (domain.Holder, error) {
	credential := domain.Credential{Secret: secret, IP: address(r), Agent: r.UserAgent()}
	if domain.IsKey(secret) {
		credential.AccountUUID = domain.ParseUUID(user)
		return g.services.Delegate(r.Context(), credential)
	}
	return g.services.Verify(r.Context(), credential)
}

func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, prefix)
	if !allowed(r.Method, path) {
		missing(w, r)
		return
	}
	user, secret, ok := r.BasicAuth()
	if !ok {
		refuse(w, http.StatusUnauthorized, "invalid_token", "Missing token")
		return
	}
	holder, err := g.identify(r, user, secret)
	var denial domain.Denial
	switch {
	case errors.Is(err, domain.ErrInvalid):
		refuse(w, http.StatusUnauthorized, "invalid_token", "The token or key is invalid or revoked")
		return
	case errors.As(err, &denial):
		refuse(w, http.StatusForbidden, "forbidden", denial.Error())
		return
	case errors.Is(err, domain.ErrUnbound):
		refuse(w, http.StatusForbidden, "unbound_account", err.Error())
		return
	case err != nil:
		fail(w, r, err)
		return
	}
	tag(r.Context(), "token", holder.ID)
	if holder.Delegated() {
		tag(r.Context(), "key", holder.Key)
	}
	if g.limiter.OnLimit(w, r, holder.ID) {
		refuse(w, http.StatusTooManyRequests, "rate_limited", "Too many requests")
		return
	}
	config, err := g.services.Config(r.Context(), holder)
	if err != nil {
		fail(w, r, err)
		return
	}
	exclusions := domain.Exclusions(config.Exclusions)
	if !config.Upload || exclusions.Everything() {
		w.WriteHeader(http.StatusOK)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	out := r.Clone(ctx)
	out.URL.Path = path
	out.URL.RawPath = ""
	if path != traces {
		g.proxy.ServeHTTP(w, out)
		return
	}
	var large *http.MaxBytesError
	request, textual, err := read(out)
	switch {
	case errors.As(err, &large):
		refuse(w, http.StatusRequestEntityTooLarge, "payload_too_large", "The request body is larger than 10 MB")
		return
	case err != nil:
		refuse(w, http.StatusBadRequest, "invalid_request", "The traces cannot be read as OTLP")
		return
	}
	sessions := stamp(request, holder)
	withheld, err := g.services.Withheld(r.Context(), holder, exclusions, sessions)
	if err != nil {
		fail(w, r, err)
		return
	}
	sessions = withhold(request, sessions, withheld)
	if len(request.ResourceSpans) == 0 {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := write(out, request, textual); err != nil {
		fail(w, r, err)
		return
	}
	result := &outcome{ResponseWriter: w, status: http.StatusOK}
	g.proxy.ServeHTTP(result, out)
	if result.status >= http.StatusMultipleChoices {
		return
	}
	if err := g.services.Captured(r.Context(), holder, sessions); err != nil {
		tag(r.Context(), "error", err.Error())
	}
}

type outcome struct {
	http.ResponseWriter
	status int
}

func (o *outcome) WriteHeader(status int) {
	o.status = status
	o.ResponseWriter.WriteHeader(status)
}

func (o *outcome) Unwrap() http.ResponseWriter {
	return o.ResponseWriter
}

func read(r *http.Request) (*collector.ExportTraceServiceRequest, bool, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, false, err
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Content-Encoding")), "gzip") {
		reader, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, false, err
		}
		if body, err = io.ReadAll(io.LimitReader(reader, limit+1)); err != nil {
			return nil, false, err
		}
		if len(body) > limit {
			return nil, false, &http.MaxBytesError{Limit: limit}
		}
		r.Header.Del("Content-Encoding")
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	textual := kind == "application/json"
	request := &collector.ExportTraceServiceRequest{}
	if textual {
		err = protojson.Unmarshal(body, request)
	} else {
		err = proto.Unmarshal(body, request)
	}
	return request, textual, err
}

func stamp(request *collector.ExportTraceServiceRequest, holder domain.Holder) []string {
	var sessions []string
	marks := traits(holder)
	for _, resource := range request.ResourceSpans {
		if resource.Resource != nil {
			resource.Resource.Attributes = scrub(resource.Resource.Attributes)
		}
		for _, scope := range resource.ScopeSpans {
			for _, span := range scope.Spans {
				span.Attributes = append(scrub(span.Attributes), marks...)
				if value := session(span); value != "" && !slices.Contains(sessions, value) {
					sessions = append(sessions, value)
				}
			}
		}
	}
	return sessions
}

func traits(holder domain.Holder) []*common.KeyValue {
	pairs := [][2]string{
		{identity, holder.Member},
		{metadata + ".member.email", holder.Email},
		{metadata + ".member.name", holder.Name},
		{metadata + ".member.external_id", holder.ExternalID},
		{metadata + ".organization.name", holder.OrganizationName},
		{metadata + ".organization.external_id", holder.OrganizationExternalID},
	}
	if holder.Delegated() {
		pairs = append(pairs, [2]string{metadata + ".member.credential", "key"}, [2]string{metadata + ".member.account_uuid", holder.AccountUUID})
	}
	var attributes []*common.KeyValue
	for _, pair := range pairs {
		if pair[1] != "" {
			attributes = append(attributes, &common.KeyValue{Key: pair[0], Value: &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: pair[1]}}})
		}
	}
	return attributes
}

func scrub(attributes []*common.KeyValue) []*common.KeyValue {
	return slices.DeleteFunc(attributes, func(attribute *common.KeyValue) bool {
		if attribute.Key == identity || attribute.Key == "langfuse.user.id" {
			return true
		}
		for _, container := range containers {
			if attribute.Key == container {
				return !clean(attribute)
			}
			if rest, found := strings.CutPrefix(attribute.Key, container+"."); found && claimed(rest) {
				return true
			}
		}
		return false
	})
}

func clean(attribute *common.KeyValue) bool {
	if list := attribute.GetValue().GetKvlistValue(); list != nil {
		list.Values = slices.DeleteFunc(list.Values, func(entry *common.KeyValue) bool { return claimed(entry.Key) })
		return true
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(attribute.GetValue().GetStringValue()), &fields); err != nil || fields == nil {
		return false
	}
	maps.DeleteFunc(fields, func(key string, _ json.RawMessage) bool { return claimed(key) })
	body, err := json.Marshal(fields)
	if err != nil {
		return false
	}
	attribute.Value = &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: string(body)}}
	return true
}

func claimed(key string) bool {
	for _, subject := range subjects {
		if key == subject || strings.HasPrefix(key, subject+".") {
			return true
		}
	}
	return false
}

func session(span *spans.Span) string {
	for _, attribute := range span.Attributes {
		if value := attribute.GetValue().GetStringValue(); (attribute.Key == "session.id" || attribute.Key == "langfuse.session.id") && value != "" {
			return value
		}
	}
	return ""
}

func withhold(request *collector.ExportTraceServiceRequest, sessions, withheld []string) []string {
	if len(withheld) == 0 {
		return sessions
	}
	for _, resource := range request.ResourceSpans {
		for _, scope := range resource.ScopeSpans {
			scope.Spans = slices.DeleteFunc(scope.Spans, func(span *spans.Span) bool { return slices.Contains(withheld, session(span)) })
		}
		resource.ScopeSpans = slices.DeleteFunc(resource.ScopeSpans, func(scope *spans.ScopeSpans) bool { return len(scope.Spans) == 0 })
	}
	request.ResourceSpans = slices.DeleteFunc(request.ResourceSpans, func(resource *spans.ResourceSpans) bool { return len(resource.ScopeSpans) == 0 })
	return slices.DeleteFunc(sessions, func(value string) bool { return slices.Contains(withheld, value) })
}

func write(r *http.Request, request *collector.ExportTraceServiceRequest, textual bool) error {
	var body []byte
	var err error
	if textual {
		body, err = protojson.Marshal(request)
	} else {
		body, err = proto.Marshal(request)
	}
	if err != nil {
		return err
	}
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	r.Header.Del("Content-Length")
	return nil
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		refuse(w, http.StatusRequestEntityTooLarge, "payload_too_large", "The request body is larger than 10 MB")
		return
	}
	tag(r.Context(), "error", err.Error())
	refuse(w, http.StatusServiceUnavailable, "unavailable", unavailable)
}

func allowed(method, path string) bool {
	for _, passage := range passages {
		if passage.method == method && passage.path.MatchString(path) {
			return true
		}
	}
	return false
}
