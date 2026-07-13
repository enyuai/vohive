package logger

import (
	"testing"
)

func TestDetectGoRunModeEnvOverride(t *testing.T) {
	tests := []struct {
		name string
		val  string
		want bool
	}{
		{"force true", "true", true},
		{"force false", "false", false},
		{"force 1", "1", true},
		{"force 0", "0", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("VOHIVE_FORCE_GO_RUN_LOG", tt.val)
			if got := detectGoRunMode(); got != tt.want {
				t.Fatalf("detectGoRunMode() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDetectGoRunModeInvalidEnvFallsBackToAutoDetect(t *testing.T) {
	// 无法解析为布尔值时忽略覆盖，回落到自动探测。测试二进制由 go test
	// 编译到 go-build 缓存目录，因此自动探测应识别为 go run 场景。
	t.Setenv("VOHIVE_FORCE_GO_RUN_LOG", "not-a-bool")
	if !detectGoRunMode() {
		t.Fatal("detectGoRunMode() = false, want true for go-build test binary")
	}
}

func TestDetectGoRunModeBlankEnvFallsBackToAutoDetect(t *testing.T) {
	t.Setenv("VOHIVE_FORCE_GO_RUN_LOG", "   ")
	if !detectGoRunMode() {
		t.Fatal("detectGoRunMode() = false, want true for go-build test binary")
	}
}

func TestIsGoRunCaches(t *testing.T) {
	// IsGoRun 使用 sync.Once，多次调用返回一致结果。
	first := IsGoRun()
	if second := IsGoRun(); second != first {
		t.Fatalf("IsGoRun not stable: %v then %v", first, second)
	}
}
