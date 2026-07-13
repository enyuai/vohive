package logger

import (
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestLookupIMSIByReader(t *testing.T) {
	readerIMSIRegistry.mu.Lock()
	readerIMSIRegistry.m["reader-A"] = "460001234567890"
	readerIMSIRegistry.m["reader-blank"] = "   "
	readerIMSIRegistry.mu.Unlock()
	t.Cleanup(func() {
		readerIMSIRegistry.mu.Lock()
		delete(readerIMSIRegistry.m, "reader-A")
		delete(readerIMSIRegistry.m, "reader-blank")
		readerIMSIRegistry.mu.Unlock()
	})

	if imsi, ok := LookupIMSIByReader(" reader-A "); !ok || imsi != "460001234567890" {
		t.Fatalf("LookupIMSIByReader = (%q, %v), want (imsi, true)", imsi, ok)
	}
	if _, ok := LookupIMSIByReader(""); ok {
		t.Error("LookupIMSIByReader(empty) ok = true, want false")
	}
	if _, ok := LookupIMSIByReader("unknown"); ok {
		t.Error("LookupIMSIByReader(unknown) ok = true, want false")
	}
	if _, ok := LookupIMSIByReader("reader-blank"); ok {
		t.Error("LookupIMSIByReader(blank value) ok = true, want false")
	}
}

func TestGetLogLevel(t *testing.T) {
	if lvl := getLogLevel(true); !lvl.Enabled(zapcore.DebugLevel) {
		t.Error("getLogLevel(true) should enable debug")
	}
	if lvl := getLogLevel(false); lvl.Enabled(zapcore.DebugLevel) {
		t.Error("getLogLevel(false) should not enable debug")
	}
}

func TestFixedWidthLevelEncoders(t *testing.T) {
	enc := zapcore.NewMapObjectEncoder()
	pae := &primitiveCapture{}

	fixedWidthLevelEncoder(zapcore.InfoLevel, pae)
	if pae.last != "INFO " {
		t.Errorf("fixedWidthLevelEncoder = %q, want 'INFO ' (padded to 5)", pae.last)
	}

	fixedWidthColorLevelEncoder(zapcore.ErrorLevel, pae)
	if pae.last == "" || pae.last == "ERROR" {
		t.Errorf("fixedWidthColorLevelEncoder = %q, want color-wrapped value", pae.last)
	}
	_ = enc
}

func TestExtractDeviceID(t *testing.T) {
	fields := []zapcore.Field{zap.String("device_id", " dev-1 "), zap.String("other", "x")}
	if v, ok := extractDeviceID(fields); !ok || v != "dev-1" {
		t.Fatalf("extractDeviceID = (%q, %v), want (dev-1, true)", v, ok)
	}

	if _, ok := extractDeviceID([]zapcore.Field{zap.String("device", "   ")}); ok {
		t.Error("extractDeviceID(blank) ok = true, want false")
	}
	if _, ok := extractDeviceID([]zapcore.Field{zap.String("nope", "y")}); ok {
		t.Error("extractDeviceID(no device key) ok = true, want false")
	}
}

func TestExtractReader(t *testing.T) {
	if v, ok := extractReader([]zapcore.Field{zap.String("reader", " r1 ")}); !ok || v != "r1" {
		t.Fatalf("extractReader = (%q, %v), want (r1, true)", v, ok)
	}
	if _, ok := extractReader([]zapcore.Field{zap.String("reader", "")}); ok {
		t.Error("extractReader(blank) ok = true, want false")
	}
}

func TestFilterDeviceFields(t *testing.T) {
	in := []zapcore.Field{zap.String("device", "d"), zap.String("device_id", "d2"), zap.String("keep", "v")}
	out := filterDeviceFields(in)
	if len(out) != 1 || out[0].Key != "keep" {
		t.Fatalf("filterDeviceFields = %+v, want only keep", out)
	}
	if got := filterDeviceFields(nil); got != nil {
		t.Errorf("filterDeviceFields(nil) = %+v, want nil", got)
	}
}

func TestResolveDeviceID(t *testing.T) {
	// 调用字段优先于上下文字段。
	if v, ok := resolveDeviceID(
		[]zapcore.Field{zap.String("device", "ctx")},
		[]zapcore.Field{zap.String("device", "call")},
	); !ok || v != "call" {
		t.Fatalf("resolveDeviceID prefers call field: got (%q, %v)", v, ok)
	}

	// 回落到 reader -> IMSI 映射。
	readerIMSIRegistry.mu.Lock()
	readerIMSIRegistry.m["res-reader"] = "imsi-9"
	readerIMSIRegistry.mu.Unlock()
	t.Cleanup(func() {
		readerIMSIRegistry.mu.Lock()
		delete(readerIMSIRegistry.m, "res-reader")
		readerIMSIRegistry.mu.Unlock()
	})
	if v, ok := resolveDeviceID(nil, []zapcore.Field{zap.String("reader", "res-reader")}); !ok || v != "imsi-9" {
		t.Fatalf("resolveDeviceID via reader = (%q, %v), want (imsi-9, true)", v, ok)
	}

	if _, ok := resolveDeviceID(nil, nil); ok {
		t.Error("resolveDeviceID(nil,nil) ok = true, want false")
	}
}

func TestDevicePrefixCorePrependsDeviceID(t *testing.T) {
	inner, logs := observer.New(zapcore.DebugLevel)
	core := &devicePrefixCore{Core: inner}

	logger := zap.New(core)
	logger.Info("hello", zap.String("device", "dev-7"))

	entry := logs.All()[0]
	if entry.Message != "[dev-7] hello" {
		t.Fatalf("Message = %q, want '[dev-7] hello'", entry.Message)
	}
	// device 字段应从输出中过滤。
	if _, ok := entry.ContextMap()["device"]; ok {
		t.Error("device field should be filtered from output")
	}
}

func TestDevicePrefixCoreWithContextField(t *testing.T) {
	inner, logs := observer.New(zapcore.DebugLevel)
	core := &devicePrefixCore{Core: inner}
	logger := zap.New(core).With(zap.String("device_id", "ctx-dev"))

	logger.Info("msg")
	entry := logs.All()[0]
	if entry.Message != "[ctx-dev] msg" {
		t.Fatalf("Message = %q, want '[ctx-dev] msg'", entry.Message)
	}
}

func TestDevicePrefixCoreNoDeviceLeavesMessage(t *testing.T) {
	inner, logs := observer.New(zapcore.DebugLevel)
	core := &devicePrefixCore{Core: inner}
	zap.New(core).Info("plain")
	if got := logs.All()[0].Message; got != "plain" {
		t.Fatalf("Message = %q, want 'plain'", got)
	}
}

func TestSetupWritesLogFile(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "app.log")

	Setup(LogConfig{Debug: true, Filename: logFile, MaxAge: 1})

	Info("setup test entry")
	_ = ZapLogger().Sync()

	// file-rotatelogs 生成按天命名的文件并维护软链目录。
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("Setup produced no log files")
	}
}

func TestSetupDefaultsAppliedInTempCwd(t *testing.T) {
	dir := t.TempDir()
	oldwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldwd) })

	// 空 Filename/MaxAge 应回落到默认 logs/app.log。
	Setup(LogConfig{})
	if _, err := os.Stat(filepath.Join(dir, "logs")); err != nil {
		t.Fatalf("default logs dir not created: %v", err)
	}
}

// primitiveCapture 实现 zapcore.PrimitiveArrayEncoder，仅记录最后追加的字符串。
type primitiveCapture struct{ last string }

func (p *primitiveCapture) AppendBool(bool)             {}
func (p *primitiveCapture) AppendByteString([]byte)     {}
func (p *primitiveCapture) AppendComplex128(complex128) {}
func (p *primitiveCapture) AppendComplex64(complex64)   {}
func (p *primitiveCapture) AppendFloat64(float64)       {}
func (p *primitiveCapture) AppendFloat32(float32)       {}
func (p *primitiveCapture) AppendInt(int)               {}
func (p *primitiveCapture) AppendInt64(int64)           {}
func (p *primitiveCapture) AppendInt32(int32)           {}
func (p *primitiveCapture) AppendInt16(int16)           {}
func (p *primitiveCapture) AppendInt8(int8)             {}
func (p *primitiveCapture) AppendString(s string)       { p.last = s }
func (p *primitiveCapture) AppendUint(uint)             {}
func (p *primitiveCapture) AppendUint64(uint64)         {}
func (p *primitiveCapture) AppendUint32(uint32)         {}
func (p *primitiveCapture) AppendUint16(uint16)         {}
func (p *primitiveCapture) AppendUint8(uint8)           {}
func (p *primitiveCapture) AppendUintptr(uintptr)       {}
