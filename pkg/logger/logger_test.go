package logger

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetupReportsFileInitializationFailure(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(parent, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("write parent file: %v", err)
	}

	err := Setup(LogConfig{Filename: filepath.Join(parent, "app.log")})
	if err == nil {
		t.Fatal("Setup() error = nil, want log file initialization error")
	}
}
