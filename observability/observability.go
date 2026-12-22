package observability

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/felixge/httpsnoop"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

var (
	requests = promauto.NewCounterVec(prometheus.CounterOpts{Name: "http_requests_total", Help: "Completed HTTP requests."}, []string{"method", "endpoint", "status"})
	duration = promauto.NewHistogramVec(prometheus.HistogramOpts{Name: "http_request_duration_seconds", Help: "HTTP request duration in seconds."}, []string{"method", "endpoint", "status"})
	business = promauto.NewCounterVec(prometheus.CounterOpts{Name: "order_events_total", Help: "Committed order events by type."}, []string{"event"})
)

func Start(service string) func() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service_name", service))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		return func() {}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		slog.Error("initialize trace exporter", "error", err)
		return func() {}
	}
	provider := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter), sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", service))))
	otel.SetTracerProvider(provider)
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := provider.Shutdown(ctx); err != nil {
			slog.Error("flush traces", "error", err)
		}
	}
}

func HTTP(next http.Handler) http.Handler {
	traced := Instrument(next)
	metrics := Metrics()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			metrics.ServeHTTP(w, r)
			return
		}
		traced.ServeHTTP(w, r)
	})
}

func Metrics() http.Handler { return promhttp.Handler() }

func Instrument(next http.Handler) http.Handler {
	traced := otelhttp.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := httpsnoop.CaptureMetrics(next, w, r)
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		if _, path, ok := strings.Cut(route, " "); ok {
			route = path
		}
		method := r.Method
		switch method {
		case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
		default:
			method = "OTHER"
		}
		requests.WithLabelValues(method, route, strconv.Itoa(m.Code)).Inc()
		duration.WithLabelValues(method, route, strconv.Itoa(m.Code)).Observe(m.Duration.Seconds())
		level := slog.LevelInfo
		if m.Code >= 500 {
			level = slog.LevelError
		} else if m.Code >= 400 {
			level = slog.LevelWarn
		}
		slog.Log(r.Context(), level, "http request", "method", method, "endpoint", route, "status", m.Code, "duration_ms", m.Duration.Milliseconds(), "trace_id", trace.SpanContextFromContext(r.Context()).TraceID().String())
	}), "http.request")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			next.ServeHTTP(w, r)
		default:
			traced.ServeHTTP(w, r)
		}
	})
}

func Transport() http.RoundTripper { return otelhttp.NewTransport(http.DefaultTransport) }

var GRPCServer = otelgrpc.NewServerHandler
var GRPCClient = otelgrpc.NewClientHandler

func Begin(ctx context.Context, operation string) (context.Context, trace.Span) {
	return otel.Tracer("marketplace").Start(ctx, operation)
}

func Headers(ctx context.Context) map[string]string {
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	return carrier
}

func Receive(ctx context.Context, operation string, headers map[string]string, handle func(context.Context) error) error {
	ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier(headers))
	ctx, span := Begin(ctx, operation)
	defer span.End()
	if err := handle(ctx); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		slog.ErrorContext(ctx, "event processing failed", "operation", operation, "trace_id", span.SpanContext().TraceID().String(), "error", err)
		return err
	}
	return nil
}

func OrderEvent(event string) { business.WithLabelValues(event).Inc() }
