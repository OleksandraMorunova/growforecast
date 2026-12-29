package queue

import (
	"context"
	"log/slog"
	"strings"
)

// monitoringLogHandler preserves the configured logger while preventing River
// error attributes from bypassing the same redaction used by the Ops API.
type monitoringLogHandler struct{ next slog.Handler }

func (h monitoringLogHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.next.Enabled(ctx, l)
}
func (h monitoringLogHandler) Handle(ctx context.Context, r slog.Record) error {
	clean := slog.NewRecord(r.Time, r.Level, SanitizeError(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool { clean.AddAttrs(cleanLogAttr(a)); return true })
	return h.next.Handle(ctx, clean)
}
func (h monitoringLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		out[i] = cleanLogAttr(a)
	}
	return monitoringLogHandler{next: h.next.WithAttrs(out)}
}
func (h monitoringLogHandler) WithGroup(name string) slog.Handler {
	return monitoringLogHandler{next: h.next.WithGroup(name)}
}
func cleanLogAttr(a slog.Attr) slog.Attr {
	key := strings.ToLower(strings.ReplaceAll(a.Key, "_", ""))
	for _, s := range []string{"password", "secret", "token", "apikey", "credential", "args"} {
		if strings.Contains(key, s) {
			return slog.String(a.Key, "[redacted]")
		}
	}
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return slog.String(a.Key, SanitizeError(v.String()))
	case slog.KindAny:
		if e, ok := v.Any().(error); ok {
			return slog.String(a.Key, SanitizeError(e.Error()))
		}
	case slog.KindGroup:
		attrs := v.Group()
		clean := make([]slog.Attr, len(attrs))
		for i, a := range attrs {
			clean[i] = cleanLogAttr(a)
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(clean...)}
	}
	return a
}
