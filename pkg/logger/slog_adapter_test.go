package logger

import (
	"context"
	"log/slog"
	"runtime"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func newObservedHandler(t *testing.T, level zapcore.LevelEnabler) (*SlogAdapter, *observer.ObservedLogs) {
	t.Helper()
	core, logs := observer.New(level)
	return NewSlogHandler(zap.New(core)), logs
}

func makeRecord(level slog.Level, msg string, attrs ...slog.Attr) slog.Record {
	r := slog.NewRecord(time.Now(), level, msg, 0)
	r.AddAttrs(attrs...)
	return r
}

func TestNewSlogHandlerNilFallsBackToGlobal(t *testing.T) {
	if h := NewSlogHandler(nil); h == nil || h.logger == nil {
		t.Fatal("NewSlogHandler(nil) did not fall back to a non-nil logger")
	}
}

func TestSlogAdapterEnabledAlwaysTrue(t *testing.T) {
	h, _ := newObservedHandler(t, zapcore.InfoLevel)
	if !h.Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("Enabled should always return true")
	}
}

func TestSlogAdapterHandleWritesFields(t *testing.T) {
	h, logs := newObservedHandler(t, zapcore.DebugLevel)

	err := h.Handle(context.Background(), makeRecord(slog.LevelInfo, "msg", slog.String("k", "v")))
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}

	all := logs.All()
	if len(all) != 1 {
		t.Fatalf("logged %d entries, want 1", len(all))
	}
	if all[0].Message != "msg" {
		t.Errorf("Message = %q, want msg", all[0].Message)
	}
	if all[0].ContextMap()["k"] != "v" {
		t.Errorf("field k = %v, want v", all[0].ContextMap()["k"])
	}
}

func TestSlogAdapterHandleSkipsBlankKeys(t *testing.T) {
	h, logs := newObservedHandler(t, zapcore.DebugLevel)

	if err := h.Handle(context.Background(), makeRecord(slog.LevelInfo, "m", slog.String("", "ignored"), slog.String("real", "x"))); err != nil {
		t.Fatal(err)
	}
	fields := logs.All()[0].ContextMap()
	if _, ok := fields[""]; ok {
		t.Error("blank key should be skipped")
	}
	if fields["real"] != "x" {
		t.Error("non-blank key dropped")
	}
}

func TestSlogAdapterCallerChain(t *testing.T) {
	h, logs := newObservedHandler(t, zapcore.DebugLevel)

	rec := makeRecord(slog.LevelInfo, "m",
		slog.String("caller", "a"),
		slog.String("caller", "b"),
		slog.String("caller", "a"), // 重复应被去重
	)
	if err := h.Handle(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	fields := logs.All()[0].ContextMap()
	if fields["caller"] != "b" {
		t.Errorf("caller = %v, want b (last unique)", fields["caller"])
	}
	if fields["caller_chain"] != "a -> b" {
		t.Errorf("caller_chain = %v, want 'a -> b'", fields["caller_chain"])
	}
}

func TestSlogAdapterReadErrorRemap(t *testing.T) {
	tests := []struct {
		name      string
		errText   string
		wantMsg   string
		wantLevel zapcore.Level
	}{
		{"eof demoted to debug", "unexpected EOF", "SIP TCP 通道读异常", zapcore.DebugLevel},
		{"closed conn demoted to debug", "use of closed network connection", "SIP TCP 通道读异常", zapcore.DebugLevel},
		{"reset demoted to warn", "connection reset by peer", "SIP TCP 通道读异常", zapcore.WarnLevel},
		{"broken pipe demoted to warn", "broken pipe", "SIP TCP 通道读异常", zapcore.WarnLevel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, logs := newObservedHandler(t, zapcore.DebugLevel)
			rec := makeRecord(slog.LevelError, "Read error", slog.String("error", tt.errText))
			if err := h.Handle(context.Background(), rec); err != nil {
				t.Fatal(err)
			}
			entry := logs.All()[0]
			if entry.Message != tt.wantMsg {
				t.Errorf("Message = %q, want %q", entry.Message, tt.wantMsg)
			}
			if entry.Level != tt.wantLevel {
				t.Errorf("Level = %v, want %v", entry.Level, tt.wantLevel)
			}
		})
	}
}

func TestSlogAdapterReadErrorUnmatchedKeepsMessage(t *testing.T) {
	h, logs := newObservedHandler(t, zapcore.DebugLevel)
	rec := makeRecord(slog.LevelError, "Read error", slog.String("error", "some other failure"))
	if err := h.Handle(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	entry := logs.All()[0]
	if entry.Message != "Read error" {
		t.Errorf("Message = %q, want unchanged 'Read error'", entry.Message)
	}
	if entry.Level != zapcore.ErrorLevel {
		t.Errorf("Level = %v, want Error", entry.Level)
	}
}

func TestSlogAdapterWithAttrs(t *testing.T) {
	h, logs := newObservedHandler(t, zapcore.DebugLevel)
	derived := h.WithAttrs([]slog.Attr{slog.String("preset", "p"), slog.String("caller", "c1")})

	if err := derived.Handle(context.Background(), makeRecord(slog.LevelInfo, "m", slog.String("caller", "c2"))); err != nil {
		t.Fatal(err)
	}
	fields := logs.All()[0].ContextMap()
	if fields["preset"] != "p" {
		t.Errorf("preset field = %v, want p", fields["preset"])
	}
	if fields["caller"] != "c2" {
		t.Errorf("caller = %v, want c2 (last in chain)", fields["caller"])
	}
	if fields["caller_chain"] != "c1 -> c2" {
		t.Errorf("caller_chain = %v, want 'c1 -> c2'", fields["caller_chain"])
	}
}

func TestSlogAdapterWithGroup(t *testing.T) {
	h, logs := newObservedHandler(t, zapcore.DebugLevel)
	grouped := h.WithGroup("svc")
	if grouped == nil {
		t.Fatal("WithGroup returned nil handler")
	}
	if err := grouped.Handle(context.Background(), makeRecord(slog.LevelInfo, "m", slog.String("k", "v"))); err != nil {
		t.Fatal(err)
	}
	all := logs.All()
	if len(all) != 1 || all[0].Message != "m" {
		t.Fatalf("grouped handler logged %+v, want single entry 'm'", all)
	}
	if all[0].ContextMap()["k"] != "v" {
		t.Errorf("field k = %v, want v", all[0].ContextMap()["k"])
	}
}

func TestDedupeNonEmpty(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"empty", nil, nil},
		{"trims and dedupes", []string{" a ", "a", "", "b", "b"}, []string{"a", "b"}},
		{"all blank", []string{"", "  "}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dedupeNonEmpty(tt.in)
			if len(got) != len(tt.want) {
				t.Fatalf("dedupeNonEmpty(%v) = %v, want %v", tt.in, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("dedupeNonEmpty(%v) = %v, want %v", tt.in, got, tt.want)
				}
			}
		})
	}
}

func TestToZapLevel(t *testing.T) {
	tests := []struct {
		in   slog.Level
		want zapcore.Level
	}{
		{slog.LevelDebug, zapcore.DebugLevel},
		{slog.LevelDebug - 4, zapcore.DebugLevel},
		{slog.LevelInfo, zapcore.InfoLevel},
		{slog.LevelWarn, zapcore.WarnLevel},
		{slog.LevelError, zapcore.ErrorLevel},
		{slog.LevelError + 4, zapcore.ErrorLevel},
	}
	for _, tt := range tests {
		if got := toZapLevel(tt.in); got != tt.want {
			t.Errorf("toZapLevel(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestCallerFromPCZero(t *testing.T) {
	if got := callerFromPC(0); got.Defined {
		t.Fatalf("callerFromPC(0) defined = true, want false")
	}
}

func TestCallerFromPCValid(t *testing.T) {
	var pcs [1]uintptr
	// 跳过 runtime.Callers 本身，捕获当前调用点。
	if n := runtime.Callers(1, pcs[:]); n == 0 {
		t.Skip("no caller PC available")
	}
	got := callerFromPC(pcs[0])
	if !got.Defined {
		t.Fatal("callerFromPC(valid) defined = false, want true")
	}
	if got.File == "" || got.Line <= 0 {
		t.Fatalf("callerFromPC produced incomplete caller: %+v", got)
	}
}
