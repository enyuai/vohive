package logger

import (
	"testing"
	"time"

	"go.uber.org/zap/zapcore"
)

func TestBroadcasterSubscribeUnsubscribe(t *testing.T) {
	b := NewBroadcaster(4)
	if b.ClientCount() != 0 {
		t.Fatalf("ClientCount = %d, want 0", b.ClientCount())
	}

	ch := b.Subscribe()
	if b.ClientCount() != 1 {
		t.Fatalf("ClientCount after Subscribe = %d, want 1", b.ClientCount())
	}

	b.Unsubscribe(ch)
	if b.ClientCount() != 0 {
		t.Fatalf("ClientCount after Unsubscribe = %d, want 0", b.ClientCount())
	}

	if _, ok := <-ch; ok {
		t.Fatal("channel should be closed after Unsubscribe")
	}
}

func TestBroadcasterBroadcastDelivers(t *testing.T) {
	b := NewBroadcaster(4)
	ch := b.Subscribe()
	defer b.Unsubscribe(ch)

	entry := LogEntry{Level: "info", Message: "hello"}
	b.Broadcast(entry)

	select {
	case got := <-ch:
		if got.Message != "hello" || got.Level != "info" {
			t.Fatalf("received %+v, want %+v", got, entry)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for broadcast")
	}
}

func TestBroadcastToMultipleSubscribers(t *testing.T) {
	b := NewBroadcaster(4)
	ch1 := b.Subscribe()
	ch2 := b.Subscribe()
	defer b.Unsubscribe(ch1)
	defer b.Unsubscribe(ch2)

	b.Broadcast(LogEntry{Message: "fanout"})

	for i, ch := range []chan LogEntry{ch1, ch2} {
		select {
		case got := <-ch:
			if got.Message != "fanout" {
				t.Fatalf("subscriber %d got %q, want fanout", i, got.Message)
			}
		case <-time.After(time.Second):
			t.Fatalf("subscriber %d timed out", i)
		}
	}
}

func TestBroadcastDropsWhenBufferFull(t *testing.T) {
	// 缓冲区为 1，第二条消息应被非阻塞丢弃而不是死锁。
	b := NewBroadcaster(1)
	ch := b.Subscribe()
	defer b.Unsubscribe(ch)

	b.Broadcast(LogEntry{Message: "first"})
	b.Broadcast(LogEntry{Message: "dropped"})

	got := <-ch
	if got.Message != "first" {
		t.Fatalf("got %q, want first", got.Message)
	}
	select {
	case extra := <-ch:
		t.Fatalf("expected no more messages, got %q", extra.Message)
	default:
	}
}

// countingEnabler 记录被查询的级别，且始终启用。
type staticLevel zapcore.Level

func (l staticLevel) Enabled(lvl zapcore.Level) bool { return lvl >= zapcore.Level(l) }

func TestSSECoreWriteSkippedWithoutClients(t *testing.T) {
	b := NewBroadcaster(4)
	core := NewSSECore(b, staticLevel(zapcore.DebugLevel))

	entry := zapcore.Entry{Level: zapcore.InfoLevel, Message: "no subscribers", Time: time.Now()}
	if err := core.Write(entry, nil); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	// 没有订阅者时不应 panic 或阻塞，也没有可断言的输出。
}

func TestSSECoreWriteDeliversEntry(t *testing.T) {
	b := NewBroadcaster(4)
	core := NewSSECore(b, staticLevel(zapcore.DebugLevel))
	ch := b.Subscribe()
	defer b.Unsubscribe(ch)

	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	entry := zapcore.Entry{Level: zapcore.WarnLevel, Message: "boom", Time: ts}
	fields := []zapcore.Field{zapcore.Field{Key: "code", Type: zapcore.Int64Type, Integer: 42}}
	if err := core.Write(entry, fields); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}

	select {
	case got := <-ch:
		if got.Message != "boom" {
			t.Errorf("Message = %q, want boom", got.Message)
		}
		if got.Level != zapcore.WarnLevel.String() {
			t.Errorf("Level = %q, want %q", got.Level, zapcore.WarnLevel.String())
		}
		if got.Time != ts.Format(time.RFC3339) {
			t.Errorf("Time = %q, want %q", got.Time, ts.Format(time.RFC3339))
		}
		if got.Fields == "" {
			t.Error("Fields empty, want serialized JSON containing code")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for SSE entry")
	}
}

func TestSSECoreCheck(t *testing.T) {
	b := NewBroadcaster(4)
	core := NewSSECore(b, staticLevel(zapcore.WarnLevel))

	// 低于阈值的级别不应被添加。
	info := zapcore.Entry{Level: zapcore.InfoLevel}
	if ce := core.Check(info, nil); ce != nil {
		t.Error("Check(info) added core although level below threshold")
	}

	warn := zapcore.Entry{Level: zapcore.WarnLevel}
	if ce := core.Check(warn, nil); ce == nil {
		t.Error("Check(warn) returned nil, want checked entry")
	}
}

func TestSSECoreWithMergesFields(t *testing.T) {
	b := NewBroadcaster(4)
	base := NewSSECore(b, staticLevel(zapcore.DebugLevel))
	derived := base.With([]zapcore.Field{zapcore.Field{Key: "ctx", Type: zapcore.StringType, String: "v"}})

	sse, ok := derived.(*SSECore)
	if !ok {
		t.Fatalf("With returned %T, want *SSECore", derived)
	}
	if len(sse.fields) != 1 || sse.fields[0].Key != "ctx" {
		t.Fatalf("derived fields = %+v, want single ctx field", sse.fields)
	}
	// 原始 core 不应被修改。
	if len(base.(*SSECore).fields) != 0 {
		t.Fatal("base core fields mutated by With")
	}
}

func TestSSECoreSync(t *testing.T) {
	core := NewSSECore(NewBroadcaster(1), staticLevel(zapcore.DebugLevel))
	if err := core.Sync(); err != nil {
		t.Fatalf("Sync returned error: %v", err)
	}
}
