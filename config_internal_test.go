package zlog

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestApplyFromFileIgnoresStaleConfig(t *testing.T) {
	dir := t.TempDir()
	firstPath := filepath.Join(dir, "first.json")
	secondPath := filepath.Join(dir, "second.json")
	if err := os.WriteFile(firstPath, []byte(`{"logLevel":"ERROR"}`), 0644); err != nil {
		t.Fatalf("write first config: %v", err)
	}
	if err := os.WriteFile(secondPath, []byte(`{"logLevel":"DEBUG"}`), 0644); err != nil {
		t.Fatalf("write second config: %v", err)
	}

	StopConfigWatch()
	SetConfig(Configure())
	SetMinLogLevel(slog.LevelDebug)

	first := ConfigureFromFile(firstPath)
	SetConfig(first)
	if GetMinLogLevel() != slog.LevelError {
		t.Fatalf("expected ERROR after first file, got %v", GetMinLogLevel())
	}

	second := ConfigureFromFile(secondPath)
	SetConfig(second)
	if GetMinLogLevel() != slog.LevelDebug {
		t.Fatalf("expected DEBUG after second file, got %v", GetMinLogLevel())
	}

	stale := logConfig{LogLevel: "ERROR"}
	stale.ApplyFromFile()
	if GetMinLogLevel() != slog.LevelDebug {
		t.Fatalf("stale callback changed min level to %v", GetMinLogLevel())
	}

	StopConfigWatch()
	SetConfig(Configure())
	SetMinLogLevel(slog.LevelDebug)
}

func TestMissingLogLevelKeepsCurrentMinLevel(t *testing.T) {
	SetMinLogLevel(slog.LevelError)
	SetConfig(logConfig{})
	if GetMinLogLevel() != slog.LevelError {
		t.Fatalf("expected ERROR to stay when file omits logLevel, got %v", GetMinLogLevel())
	}
	SetConfig(Configure())
	SetMinLogLevel(slog.LevelDebug)
}
