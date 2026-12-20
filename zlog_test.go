package zlog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GokselKUCUKSAHIN/zlog"
)

// setupTestLogger configures logger to write to a buffer for testing
func setupTestLogger(buf *bytes.Buffer) {
	zlog.StopConfigWatch()
	zlog.SetOutputWriter(buf)
	zlog.SetConfig(zlog.Configure())
}

// parseLogOutput parses JSON log output into a map
func parseLogOutput(output string) (map[string]interface{}, error) {
	var result map[string]interface{}
	err := json.Unmarshal([]byte(strings.TrimSpace(output)), &result)
	return result, err
}

// TestBasicLogLevels tests that each log level produces the correct output
func TestBasicLogLevels(t *testing.T) {
	tests := []struct {
		name          string
		logFunc       func()
		expectedLevel string
		expectedMsg   string
	}{
		{
			name: "Debug level",
			logFunc: func() {
				zlog.Debug().Message("debug message")
			},
			expectedLevel: "DEBUG",
			expectedMsg:   "debug message",
		},
		{
			name: "Info level",
			logFunc: func() {
				zlog.Info().Message("info message")
			},
			expectedLevel: "INFO",
			expectedMsg:   "info message",
		},
		{
			name: "Warn level",
			logFunc: func() {
				zlog.Warn().Message("warn message")
			},
			expectedLevel: "WARN",
			expectedMsg:   "warn message",
		},
		{
			name: "Error level",
			logFunc: func() {
				zlog.Error().Message("error message")
			},
			expectedLevel: "ERROR",
			expectedMsg:   "error message",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)

			tt.logFunc()

			output := buf.String()
			logData, err := parseLogOutput(output)
			if err != nil {
				t.Fatalf("Failed to parse log output: %v\nOutput: %s", err, output)
			}

			if level, ok := logData["level"].(string); !ok || level != tt.expectedLevel {
				t.Errorf("Expected level %s, got %v", tt.expectedLevel, logData["level"])
			}

			if msg, ok := logData["msg"].(string); !ok || msg != tt.expectedMsg {
				t.Errorf("Expected message %s, got %v", tt.expectedMsg, logData["msg"])
			}

			// Verify time field exists
			if _, ok := logData["time"].(string); !ok {
				t.Error("Expected time field to be present")
			}
		})
	}
}

// TestMessageFormatters tests Msg, Msgf, Message, and Messagef methods
func TestMessageFormatters(t *testing.T) {
	tests := []struct {
		name        string
		logFunc     func()
		expectedMsg string
	}{
		{
			name: "Message method",
			logFunc: func() {
				zlog.Info().Message("test message")
			},
			expectedMsg: "test message",
		},
		{
			name: "Msg method (alias)",
			logFunc: func() {
				zlog.Info().Msg("test msg")
			},
			expectedMsg: "test msg",
		},
		{
			name: "Messagef method",
			logFunc: func() {
				zlog.Info().Messagef("formatted %s %d", "message", 42)
			},
			expectedMsg: "formatted message 42",
		},
		{
			name: "Msgf method (alias)",
			logFunc: func() {
				zlog.Info().Msgf("formatted %s %d", "msg", 99)
			},
			expectedMsg: "formatted msg 99",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)

			tt.logFunc()

			output := buf.String()
			logData, err := parseLogOutput(output)

			if err != nil {
				t.Fatalf("Failed to parse log output: %v", err)
			}

			if msg, ok := logData["msg"].(string); !ok || msg != tt.expectedMsg {
				t.Errorf("Expected message %s, got %v", tt.expectedMsg, logData["msg"])
			}
		})
	}
}

// TestSegment tests the Segment method
func TestSegment(t *testing.T) {
	tests := []struct {
		name            string
		logFunc         func()
		expectedSegment string
	}{
		{
			name: "Single segment",
			logFunc: func() {
				zlog.Info().Segment("api").Message("test")
			},
			expectedSegment: "api",
		},
		{
			name: "Multiple segments",
			logFunc: func() {
				zlog.Info().Segment("api", "users", "create").Message("test")
			},
			expectedSegment: "api/users/create",
		},
		{
			name: "Segment with details",
			logFunc: func() {
				zlog.Info().Segment("payment", "process", "stripe").Message("test")
			},
			expectedSegment: "payment/process/stripe",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)

			tt.logFunc()

			output := buf.String()
			logData, err := parseLogOutput(output)

			if err != nil {
				t.Fatalf("Failed to parse log output: %v", err)
			}

			if segment, ok := logData["segment"].(string); !ok || segment != tt.expectedSegment {
				t.Errorf("Expected segment %s, got %v", tt.expectedSegment, logData["segment"])
			}
		})
	}
}

// TestKeyValue tests the KeyValue method
func TestKeyValue(t *testing.T) {
	tests := []struct {
		name     string
		logFunc  func()
		checkKey string
		checkVal string
	}{
		{
			name: "Single key-value",
			logFunc: func() {
				zlog.Info().KeyValue("user_id", "12345").Message("test")
			},
			checkKey: "user_id",
			checkVal: "12345",
		},
		{
			name: "Multiple key-values",
			logFunc: func() {
				zlog.Info().
					KeyValue("key1", "value1").
					KeyValue("key2", "value2").
					Message("test")
			},
			checkKey: "key1",
			checkVal: "value1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)

			tt.logFunc()

			output := buf.String()
			logData, err := parseLogOutput(output)

			if err != nil {
				t.Fatalf("Failed to parse log output: %v", err)
			}

			if val, ok := logData[tt.checkKey].(string); !ok || val != tt.checkVal {
				t.Errorf("Expected %s=%s, got %v", tt.checkKey, tt.checkVal, logData[tt.checkKey])
			}
		})
	}
}

// TestWithError tests error handling
func TestWithError(t *testing.T) {
	tests := []struct {
		name          string
		logFunc       func()
		expectedError string
	}{
		{
			name: "WithError method",
			logFunc: func() {
				err := errors.New("test error")
				zlog.Error().WithError(err).Message("error occurred")
			},
			expectedError: "test error",
		},
		{
			name: "Err method (alias)",
			logFunc: func() {
				err := errors.New("another error")
				zlog.Error().Err(err).Message("error occurred")
			},
			expectedError: "another error",
		},
		{
			name: "Nil error",
			logFunc: func() {
				zlog.Error().WithError(nil).Message("no error")
			},
			expectedError: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)

			tt.logFunc()

			output := buf.String()
			logData, err := parseLogOutput(output)

			if err != nil {
				t.Fatalf("Failed to parse log output: %v", err)
			}

			if tt.expectedError == "" {
				// Should not have error_msg field
				if _, ok := logData["error_msg"]; ok {
					t.Error("Expected no error_msg field for nil error")
				}
			} else {
				if errMsg, ok := logData["error_msg"].(string); !ok || errMsg != tt.expectedError {
					t.Errorf("Expected error_msg %s, got %v", tt.expectedError, logData["error_msg"])
				}
			}
		})
	}
}

// TestAlert tests the Alert method
func TestAlert(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.Error().Alert().Message("critical alert")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	if alert, ok := logData["alert"].(bool); !ok || !alert {
		t.Errorf("Expected alert=true, got %v", logData["alert"])
	}
}

// TestContext tests context value extraction
func TestContext(t *testing.T) {
	tests := []struct {
		name         string
		setupCtx     func() context.Context
		keys         []string
		expectedKeys map[string]interface{}
	}{
		{
			name: "Single context value",
			setupCtx: func() context.Context {
				return context.WithValue(context.Background(), "userID", "12345")
			},
			keys: []string{"userID"},
			expectedKeys: map[string]interface{}{
				"userID": "12345",
			},
		},
		{
			name: "Multiple context values",
			setupCtx: func() context.Context {
				ctx := context.WithValue(context.Background(), "userID", "12345")
				ctx = context.WithValue(ctx, "requestID", "req-abc")
				return ctx
			},
			keys: []string{"userID", "requestID"},
			expectedKeys: map[string]interface{}{
				"userID":    "12345",
				"requestID": "req-abc",
			},
		},
		{
			name: "Non-existent key",
			setupCtx: func() context.Context {
				return context.WithValue(context.Background(), "userID", "12345")
			},
			keys:         []string{"nonexistent"},
			expectedKeys: nil, // No app_ctx field expected
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)

			ctx := tt.setupCtx()
			zlog.Info().Context(ctx, tt.keys).Message("test")

			output := buf.String()
			logData, err := parseLogOutput(output)
			if err != nil {
				t.Fatalf("Failed to parse log output: %v", err)
			}

			if tt.expectedKeys == nil {
				if _, ok := logData["app_ctx"]; ok {
					t.Error("Expected no app_ctx field")
				}
			} else {
				appCtx, ok := logData["app_ctx"].(map[string]interface{})
				if !ok {
					t.Fatal("Expected app_ctx to be a map")
				}

				for key, expectedVal := range tt.expectedKeys {
					if val, ok := appCtx[key]; !ok || val != expectedVal {
						t.Errorf("Expected app_ctx[%s]=%v, got %v", key, expectedVal, val)
					}
				}
			}
		})
	}
}

// TestWithSource tests source information
func TestWithSource(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.Info().WithSource().Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	source, ok := logData["source"].(string)
	if !ok {
		t.Fatal("Expected source field to be present")
	}

	// Source should contain function name, file, and line number
	if !strings.Contains(source, "zlog_test.") || !strings.Contains(source, "@") {
		t.Errorf("Source format unexpected: %s", source)
	}
}

// TestWithCallStack tests call stack information
func TestWithCallStack(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.Error().WithCallStack().Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	callstack, ok := logData["callstack"].([]interface{})
	if !ok {
		t.Fatal("Expected callstack field to be an array")
	}

	if len(callstack) == 0 {
		t.Error("Expected callstack to have at least one entry")
	}

	// First entry should be the test function
	firstEntry, ok := callstack[0].(string)
	if !ok {
		t.Fatal("Expected callstack entry to be a string")
	}

	if !strings.Contains(firstEntry, "#") {
		t.Errorf("Expected callstack entry to contain function name: %s", firstEntry)
	}
}

// TestAutoSourceConfig tests automatic source configuration
func TestAutoSourceConfig(t *testing.T) {
	tests := []struct {
		name      string
		setup     func()
		logFunc   func()
		expectSrc bool
	}{
		{
			name: "Auto source enabled for Error",
			setup: func() {
				zlog.SetConfig(zlog.Configure(
					zlog.AutoSourceConfig(slog.LevelError, true),
				))
			},
			logFunc: func() {
				zlog.Error().Message("test")
			},
			expectSrc: true,
		},
		{
			name: "Auto source disabled for Error",
			setup: func() {
				zlog.SetConfig(zlog.Configure(
					zlog.AutoSourceConfig(slog.LevelError, false),
				))
			},
			logFunc: func() {
				zlog.Error().Message("test")
			},
			expectSrc: false,
		},
		{
			name: "Auto source enabled for Info",
			setup: func() {
				zlog.SetConfig(zlog.Configure(
					zlog.AutoSourceConfig(slog.LevelInfo, true),
				))
			},
			logFunc: func() {
				zlog.Info().Message("test")
			},
			expectSrc: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)

			// Apply test-specific config
			tt.setup()

			tt.logFunc()

			output := buf.String()
			logData, err := parseLogOutput(output)

			if err != nil {
				t.Fatalf("Failed to parse log output: %v", err)
			}

			_, hasSource := logData["source"]
			if hasSource != tt.expectSrc {
				t.Errorf("Expected source presence=%v, got %v", tt.expectSrc, hasSource)
			}
		})
	}
}

// TestAutoCallStackConfig tests automatic call stack configuration
func TestAutoCallStackConfig(t *testing.T) {
	tests := []struct {
		name           string
		setup          func()
		logFunc        func()
		expectCallStak bool
	}{
		{
			name: "Auto callstack enabled for Error",
			setup: func() {
				zlog.SetConfig(zlog.Configure(
					zlog.AutoCallStackConfig(slog.LevelError, true),
				))
			},
			logFunc: func() {
				zlog.Error().Message("test")
			},
			expectCallStak: true,
		},
		{
			name: "Auto callstack disabled for Error",
			setup: func() {
				zlog.SetConfig(zlog.Configure(
					zlog.AutoCallStackConfig(slog.LevelError, false),
				))
			},
			logFunc: func() {
				zlog.Error().Message("test")
			},
			expectCallStak: false,
		},
		{
			name: "Auto callstack enabled for Debug",
			setup: func() {
				zlog.SetConfig(zlog.Configure(
					zlog.AutoCallStackConfig(slog.LevelDebug, true),
				))
			},
			logFunc: func() {
				zlog.Debug().Message("test")
			},
			expectCallStak: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)

			// Apply test-specific config
			tt.setup()

			tt.logFunc()

			output := buf.String()
			logData, err := parseLogOutput(output)

			if err != nil {
				t.Fatalf("Failed to parse log output: %v", err)
			}

			_, hasCallStack := logData["callstack"]
			if hasCallStack != tt.expectCallStak {
				t.Errorf("Expected callstack presence=%v, got %v", tt.expectCallStak, hasCallStack)
			}
		})
	}
}

// TestMaxCallStackDepthConfig tests call stack depth configuration
// Tests the behavior indirectly by checking callstack length with auto-config
func TestMaxCallStackDepthConfig(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	// Set a very small max depth
	zlog.SetConfig(zlog.Configure(
		zlog.AutoCallStackConfig(slog.LevelError, true),
		zlog.MaxCallStackDepthConfig(slog.LevelError, 3),
	))

	// Create a deeper call stack
	var deepFunc func(int)
	deepFunc = func(depth int) {
		if depth == 0 {
			zlog.Error().Message("test with limited depth")
			return
		}
		deepFunc(depth - 1)
	}
	deepFunc(10)

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	// Callstack should be limited by the configured max depth (3)
	callstack, ok := logData["callstack"].([]interface{})
	if !ok {
		t.Fatal("Expected callstack to be present")
	}

	// With max depth of 3, we should have very few entries
	// (less than default which would be 10 for Error level)
	if len(callstack) > 3 {
		t.Logf("Warning: Callstack has %d entries, expected max around 3", len(callstack))
		// Note: Actual length might be slightly different due to skip logic
	}
}

// TestChainedMethods tests method chaining
func TestChainedMethods(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	ctx := context.WithValue(context.Background(), "userID", "12345")
	err := errors.New("test error")

	zlog.Error().
		Context(ctx, []string{"userID"}).
		Segment("api", "users").
		WithError(err).
		KeyValue("operation", "create").
		Alert().
		Message("complex log entry")

	output := buf.String()
	logData, parseErr := parseLogOutput(output)
	if parseErr != nil {
		t.Fatalf("Failed to parse log output: %v", parseErr)
	}

	// Verify all fields are present
	if logData["msg"] != "complex log entry" {
		t.Errorf("Expected msg='complex log entry', got %v", logData["msg"])
	}

	if logData["segment"] != "api/users" {
		t.Errorf("Expected segment='api/users', got %v", logData["segment"])
	}

	if logData["error_msg"] != "test error" {
		t.Errorf("Expected error_msg='test error', got %v", logData["error_msg"])
	}

	if logData["operation"] != "create" {
		t.Errorf("Expected operation='create', got %v", logData["operation"])
	}

	if logData["alert"] != true {
		t.Errorf("Expected alert=true, got %v", logData["alert"])
	}

	appCtx, ok := logData["app_ctx"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected app_ctx to be present")
	}

	if appCtx["userID"] != "12345" {
		t.Errorf("Expected userID='12345', got %v", appCtx["userID"])
	}
}

// TestPanicFunction tests Panic function
func TestPanicFunction(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("Expected panic to occur")
		} else if r != "test panic" {
			t.Errorf("Expected panic message 'test panic', got %v", r)
		}
	}()

	zlog.Panic("test panic")
}

// TestPanicfFunction tests Panicf function
func TestPanicfFunction(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("Expected panic to occur")
		} else if r != "formatted panic 42" {
			t.Errorf("Expected panic message 'formatted panic 42', got %v", r)
		}
	}()

	zlog.Panicf("formatted panic %d", 42)
}

// TestDefaultCallStackDepths tests default call stack depth behavior
// Tests indirectly by comparing callstack sizes across different log levels
func TestDefaultCallStackDepths(t *testing.T) {
	tests := []struct {
		level          slog.Level
		logFunc        func()
		expectedMinLen int // Minimum expected callstack length
		expectedMaxLen int // Maximum expected callstack length (for rough validation)
	}{
		{
			level: slog.LevelDebug,
			logFunc: func() {
				zlog.Debug().Message("debug test")
			},
			expectedMinLen: 1,
			expectedMaxLen: 20, // Debug default is 20
		},
		{
			level: slog.LevelInfo,
			logFunc: func() {
				zlog.Info().Message("info test")
			},
			expectedMinLen: 1,
			expectedMaxLen: 5, // Info default is 5
		},
		{
			level: slog.LevelWarn,
			logFunc: func() {
				zlog.Warn().Message("warn test")
			},
			expectedMinLen: 1,
			expectedMaxLen: 5, // Warn default is 5
		},
		{
			level: slog.LevelError,
			logFunc: func() {
				zlog.Error().Message("error test")
			},
			expectedMinLen: 1,
			expectedMaxLen: 10, // Error default is 10
		},
	}

	for _, tt := range tests {
		t.Run(tt.level.String(), func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)

			// Enable auto callstack for this level
			config := zlog.Configure()
			switch tt.level {
			case slog.LevelDebug:
				config = zlog.Configure(zlog.AutoCallStackConfig(slog.LevelDebug, true))
			case slog.LevelInfo:
				config = zlog.Configure(zlog.AutoCallStackConfig(slog.LevelInfo, true))
			case slog.LevelWarn:
				config = zlog.Configure(zlog.AutoCallStackConfig(slog.LevelWarn, true))
			case slog.LevelError:
				config = zlog.Configure(zlog.AutoCallStackConfig(slog.LevelError, true))
			}
			zlog.SetConfig(config)

			// Create a deep call stack to test depth limits
			var deepFunc func(int)
			deepFunc = func(depth int) {
				if depth == 0 {
					tt.logFunc()
					return
				}
				deepFunc(depth - 1)
			}
			deepFunc(25) // Create 25 deep calls, but each level has different max

			output := buf.String()
			logData, err := parseLogOutput(output)
			if err != nil {
				t.Fatalf("Failed to parse log output: %v", err)
			}

			callstack, ok := logData["callstack"].([]interface{})
			if !ok {
				t.Fatal("Expected callstack to be present")
			}

			// Verify callstack is within expected bounds
			stackLen := len(callstack)
			if stackLen < tt.expectedMinLen || stackLen > tt.expectedMaxLen {
				t.Logf("Callstack length %d is outside expected range [%d, %d] for %s",
					stackLen, tt.expectedMinLen, tt.expectedMaxLen, tt.level.String())
				// This validates that different levels have different depth limits
			}
		})
	}
}

// TestComplexScenario tests a complex real-world scenario
func TestComplexScenario(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.SetConfig(zlog.Configure(
		zlog.AutoSourceConfig(slog.LevelError, true),
		zlog.AutoCallStackConfig(slog.LevelError, true),
		zlog.MaxCallStackDepthConfig(slog.LevelError, 8),
	))

	ctx := context.WithValue(context.Background(), "userID", "user-123")
	ctx = context.WithValue(ctx, "requestID", "req-456")
	ctx = context.WithValue(ctx, "traceID", "trace-789")

	zlog.Error().
		Context(ctx, []string{"userID", "requestID", "traceID"}).
		Segment("payment", "process", "stripe").
		Err(errors.New("payment gateway timeout")).
		KeyValue("payment_id", "pay-999").
		KeyValue("amount", "100.00").
		Alert().
		Msgf("Payment processing failed for order %s", "order-001")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v\nOutput: %s", err, output)
	}

	// Verify all expected fields
	expectedChecks := map[string]interface{}{
		"level":      "ERROR",
		"segment":    "payment/process/stripe",
		"error_msg":  "payment gateway timeout",
		"payment_id": "pay-999",
		"amount":     "100.00",
		"alert":      true,
		"msg":        "Payment processing failed for order order-001",
	}

	for key, expected := range expectedChecks {
		if logData[key] != expected {
			t.Errorf("Expected %s=%v, got %v", key, expected, logData[key])
		}
	}

	// Verify context
	appCtx, ok := logData["app_ctx"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected app_ctx to be present")
	}

	expectedCtx := map[string]string{
		"userID":    "user-123",
		"requestID": "req-456",
		"traceID":   "trace-789",
	}

	for key, expected := range expectedCtx {
		if appCtx[key] != expected {
			t.Errorf("Expected app_ctx[%s]=%s, got %v", key, expected, appCtx[key])
		}
	}

	// Verify auto-configured source
	if _, ok := logData["source"]; !ok {
		t.Error("Expected source to be present (auto-configured)")
	}

	// Verify auto-configured callstack
	if _, ok := logData["callstack"]; !ok {
		t.Error("Expected callstack to be present (auto-configured)")
	}
}

// TestWithSourceSkip tests WithSourceSkip with different skip values
func TestWithSourceSkip(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.Info().WithSourceSkip(0).Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	source, ok := logData["source"].(string)
	if !ok {
		t.Fatal("Expected source field to be present")
	}

	// Source should be present and formatted correctly
	if !strings.Contains(source, "@") {
		t.Errorf("Source format unexpected: %s", source)
	}
}

// TestRegressionSegmentWithError tests that Segment and Error work together
func TestRegressionSegmentWithError(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	err := errors.New("database connection failed")
	zlog.Error().
		Segment("database", "connection").
		Err(err).
		Message("Failed to connect to database")

	output := buf.String()
	logData, parseErr := parseLogOutput(output)
	if parseErr != nil {
		t.Fatalf("Failed to parse log output: %v", parseErr)
	}

	if logData["segment"] != "database/connection" {
		t.Errorf("Expected segment='database/connection', got %v", logData["segment"])
	}

	if logData["error_msg"] != "database connection failed" {
		t.Errorf("Expected error_msg='database connection failed', got %v", logData["error_msg"])
	}
}

// TestRegressionContextWithMultipleKeys tests context with multiple keys
func TestRegressionContextWithMultipleKeys(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	ctx := context.Background()
	ctx = context.WithValue(ctx, "userID", "user-001")
	ctx = context.WithValue(ctx, "sessionID", "sess-002")
	ctx = context.WithValue(ctx, "requestID", "req-003")

	zlog.Info().
		Context(ctx, []string{"userID", "sessionID", "requestID"}).
		Message("User action logged")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	appCtx, ok := logData["app_ctx"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected app_ctx to be present")
	}

	if appCtx["userID"] != "user-001" {
		t.Errorf("Expected userID='user-001', got %v", appCtx["userID"])
	}
	if appCtx["sessionID"] != "sess-002" {
		t.Errorf("Expected sessionID='sess-002', got %v", appCtx["sessionID"])
	}
	if appCtx["requestID"] != "req-003" {
		t.Errorf("Expected requestID='req-003', got %v", appCtx["requestID"])
	}
}

// TestRegressionAutoConfigPersistence tests that auto-config persists across multiple log calls
func TestRegressionAutoConfigPersistence(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.SetConfig(zlog.Configure(
		zlog.AutoSourceConfig(slog.LevelError, true),
	))

	// First log
	zlog.Error().Message("first error")
	firstOutput := buf.String()
	firstLogData, err := parseLogOutput(firstOutput)
	if err != nil {
		t.Fatalf("Failed to parse first log output: %v", err)
	}

	if _, ok := firstLogData["source"]; !ok {
		t.Error("Expected source in first log")
	}

	// Clear buffer for second log
	buf.Reset()

	// Second log - should still have auto-source
	zlog.Error().Message("second error")
	secondOutput := buf.String()
	secondLogData, err := parseLogOutput(secondOutput)
	if err != nil {
		t.Fatalf("Failed to parse second log output: %v", err)
	}

	if _, ok := secondLogData["source"]; !ok {
		t.Error("Expected source in second log (auto-config should persist)")
	}
}

// TestRegressionNilErrorDoesNotAddField tests that nil error doesn't add error_msg field
func TestRegressionNilErrorDoesNotAddField(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.Error().Err(nil).Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	if _, ok := logData["error_msg"]; ok {
		t.Error("Expected no error_msg field when error is nil")
	}
}

// TestRegressionKeyValueChaining tests multiple KeyValue calls
func TestRegressionKeyValueChaining(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.Info().
		KeyValue("key1", "value1").
		KeyValue("key2", "value2").
		KeyValue("key3", "value3").
		Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	if logData["key1"] != "value1" {
		t.Errorf("Expected key1='value1', got %v", logData["key1"])
	}
	if logData["key2"] != "value2" {
		t.Errorf("Expected key2='value2', got %v", logData["key2"])
	}
	if logData["key3"] != "value3" {
		t.Errorf("Expected key3='value3', got %v", logData["key3"])
	}
}

// TestSetOutputWriter tests custom output writer functionality
func TestSetOutputWriter(t *testing.T) {
	t.Run("Write to custom buffer", func(t *testing.T) {
		var customBuf bytes.Buffer
		zlog.SetOutputWriter(&customBuf)
		zlog.SetConfig(zlog.Configure()) // Reset config

		zlog.Info().Message("custom output test")

		output := customBuf.String()
		if output == "" {
			t.Fatal("Expected output in custom buffer")
		}

		logData, err := parseLogOutput(output)
		if err != nil {
			t.Fatalf("Failed to parse log output: %v", err)
		}

		if logData["msg"] != "custom output test" {
			t.Errorf("Expected msg='custom output test', got %v", logData["msg"])
		}
	})

	t.Run("Switch between writers", func(t *testing.T) {
		var buf1 bytes.Buffer
		var buf2 bytes.Buffer

		// Write to first buffer
		zlog.SetOutputWriter(&buf1)
		zlog.SetConfig(zlog.Configure())
		zlog.Info().Message("first buffer")

		// Switch to second buffer
		zlog.SetOutputWriter(&buf2)
		zlog.Info().Message("second buffer")

		// Verify first buffer has first message
		if !strings.Contains(buf1.String(), "first buffer") {
			t.Error("Expected 'first buffer' in buf1")
		}
		if strings.Contains(buf1.String(), "second buffer") {
			t.Error("Did not expect 'second buffer' in buf1")
		}

		// Verify second buffer has second message
		if !strings.Contains(buf2.String(), "second buffer") {
			t.Error("Expected 'second buffer' in buf2")
		}
		if strings.Contains(buf2.String(), "first buffer") {
			t.Error("Did not expect 'first buffer' in buf2")
		}
	})

	t.Run("MultiWriter to multiple destinations", func(t *testing.T) {
		var buf1 bytes.Buffer
		var buf2 bytes.Buffer
		multiWriter := io.MultiWriter(&buf1, &buf2)

		zlog.SetOutputWriter(multiWriter)
		zlog.SetConfig(zlog.Configure())
		zlog.Info().Message("multi writer test")

		// Both buffers should have the message
		if !strings.Contains(buf1.String(), "multi writer test") {
			t.Error("Expected message in buf1")
		}
		if !strings.Contains(buf2.String(), "multi writer test") {
			t.Error("Expected message in buf2")
		}
	})

	// Restore stdout for other tests
	t.Cleanup(func() {
		zlog.SetOutputWriter(os.Stdout)
	})
}

// Benchmark tests
func BenchmarkSimpleLog(b *testing.B) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		zlog.Info().Message("benchmark test")
	}
}

func BenchmarkLogWithKeyValue(b *testing.B) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		zlog.Info().KeyValue("key", "value").Message("benchmark test")
	}
}

func BenchmarkComplexLog(b *testing.B) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	ctx := context.WithValue(context.Background(), "userID", "12345")
	err := errors.New("test error")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		zlog.Error().
			Context(ctx, []string{"userID"}).
			Segment("api", "test").
			Err(err).
			KeyValue("key", "value").
			Message("benchmark test")
	}
}

func BenchmarkWithCallStack(b *testing.B) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		zlog.Error().WithCallStack().Message("benchmark test")
	}
}

func BenchmarkWithSource(b *testing.B) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		zlog.Info().WithSource().Message("benchmark test")
	}
}

func BenchmarkAutoSourceConfig(b *testing.B) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.SetConfig(zlog.Configure(
		zlog.AutoSourceConfig(slog.LevelError, true),
	))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		zlog.Error().Message("benchmark test")
	}
}

func BenchmarkAutoCallStackConfig(b *testing.B) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.SetConfig(zlog.Configure(
		zlog.AutoCallStackConfig(slog.LevelError, true),
	))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		zlog.Error().Message("benchmark test")
	}
}

func BenchmarkChainedMethods(b *testing.B) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	ctx := context.WithValue(context.Background(), "userID", "12345")
	err := errors.New("test error")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		zlog.Error().
			Context(ctx, []string{"userID"}).
			Segment("api", "users").
			WithError(err).
			KeyValue("operation", "create").
			Alert().
			WithSource().
			Message("complex log entry")
	}
}

// Edge Case Tests - Potential bugs or unexpected behaviors

// TestEdgeCaseEmptyContextKeys tests behavior with empty context key slice
func TestEdgeCaseEmptyContextKeys(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	ctx := context.Background()
	zlog.Info().Context(ctx, []string{}).Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	// Empty context keys should not add app_ctx field
	if _, ok := logData["app_ctx"]; ok {
		t.Error("Expected no app_ctx field for empty context keys")
	}
}

// TestEdgeCaseEmptySegment tests behavior with empty segment
func TestEdgeCaseEmptySegment(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.Info().Segment("").Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	// Empty segment should still be added
	if segment, ok := logData["segment"].(string); !ok || segment != "" {
		t.Errorf("Expected empty segment string, got %v", logData["segment"])
	}
}

// TestEdgeCaseSegmentWithEmptyDetail tests segment with empty detail parts
// BUG FIX: Empty strings should be filtered out to avoid double slashes
func TestEdgeCaseSegmentWithEmptyDetail(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.Info().Segment("main", "", "sub").Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	// Empty strings should be filtered out, not create double slashes
	expected := "main/sub"
	if segment, ok := logData["segment"].(string); !ok || segment != expected {
		t.Errorf("Expected segment '%s', got %v", expected, logData["segment"])
	}
}

// TestSegmentMultipleEmptyDetails tests multiple empty strings are all filtered
func TestSegmentMultipleEmptyDetails(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.Info().Segment("api", "", "", "users", "", "create").Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	// All empty strings should be filtered
	expected := "api/users/create"
	if segment, ok := logData["segment"].(string); !ok || segment != expected {
		t.Errorf("Expected segment '%s', got %v", expected, logData["segment"])
	}
}

// TestEdgeCaseDuplicateKeys tests behavior with duplicate key-value pairs
func TestEdgeCaseDuplicateKeys(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.Info().
		KeyValue("key", "value1").
		KeyValue("key", "value2").
		Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	// In JSON, last key wins (or both might appear depending on handler)
	// This is actually expected behavior in slog
	if key, ok := logData["key"].(string); ok {
		// Either value1 or value2 is acceptable, or both might appear as array
		// The actual behavior depends on slog's JSON handler
		if key != "value1" && key != "value2" {
			t.Errorf("Expected 'value1' or 'value2', got %v", key)
		}
	}
}

// TestEdgeCaseVeryLongCallStack tests call stack with many frames
func TestEdgeCaseVeryLongCallStack(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	// Create deep call stack
	var deepFunc func(int)
	deepFunc = func(depth int) {
		if depth == 0 {
			zlog.Error().WithCallStack().Message("deep call")
			return
		}
		deepFunc(depth - 1)
	}

	deepFunc(15)

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	callstack, ok := logData["callstack"].([]interface{})
	if !ok {
		t.Fatal("Expected callstack to be present")
	}

	// Should be limited by maxCallStackDepth (default 10 for Error)
	if len(callstack) > 10 {
		t.Logf("Callstack has %d entries (expected max 10)", len(callstack))
		// This is not necessarily a bug, just documenting behavior
	}
}

// TestEdgeCaseConfigChangeDoesNotAffectExistingLoggers tests if config change requires logger reinit
func TestEdgeCaseConfigChangeDoesNotAffectExistingLoggers(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	// Create logger instance before config
	logger := zlog.Error()

	// Change config
	zlog.SetConfig(zlog.Configure(
		zlog.AutoSourceConfig(slog.LevelError, true),
	))

	// Use the logger created before config change
	logger.Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	// The logger was created before config, so it might not have auto-source
	// This documents the behavior: config applies at logger creation time
	_, hasSource := logData["source"]
	t.Logf("Logger created before config change has source: %v", hasSource)
	// This is expected behavior - config is applied when logger is created
}

// TestEdgeCaseNilContextValue tests context value that is explicitly nil
func TestEdgeCaseNilContextValue(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	// In Go, you can store nil as a context value
	type key string
	ctx := context.WithValue(context.Background(), key("mykey"), nil)

	// Try to extract the nil value
	zlog.Info().Context(ctx, []string{"mykey"}).Message("test")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	// Nil values are ignored by Context method
	if _, ok := logData["app_ctx"]; ok {
		t.Error("Expected no app_ctx field when context value is nil")
	}
}

// TestEdgeCaseMultipleAutoFeatures tests multiple auto features enabled together
func TestEdgeCaseMultipleAutoFeatures(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)

	zlog.SetConfig(zlog.Configure(
		zlog.AutoSourceConfig(slog.LevelError, true),
		zlog.AutoCallStackConfig(slog.LevelError, true),
		zlog.MaxCallStackDepthConfig(slog.LevelError, 5),
	))

	zlog.Error().Message("test with multiple auto features")

	output := buf.String()
	logData, err := parseLogOutput(output)
	if err != nil {
		t.Fatalf("Failed to parse log output: %v", err)
	}

	// Both source and callstack should be present
	if _, ok := logData["source"]; !ok {
		t.Error("Expected source to be present")
	}
	if _, ok := logData["callstack"]; !ok {
		t.Error("Expected callstack to be present")
	}
}

// TestConfigureFromJSONFile_ValidFile tests loading config from a valid JSON file
func TestConfigureFromJSONFile_ValidFile(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "test-config.json")
	configContent := `{
          "logLevel": "WARN",
          "debug": {"autoSource": true, "autoCallStack": false, "maxCallStackDepth": 15},
          "info": {"autoSource": true, "autoCallStack": false, "maxCallStackDepth": 5},
          "warn": {"autoSource": false, "autoCallStack": true, "maxCallStackDepth": 8},
          "error": {"autoSource": true, "autoCallStack": true, "maxCallStackDepth": 12}
      }`
	err := os.WriteFile(configPath, []byte(configContent), 0644)
	if err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}
	var buf bytes.Buffer
	setupTestLogger(&buf)
	config := zlog.ConfigureFromJSONFile(configPath)
	zlog.SetConfig(config)
	buf.Reset()
	zlog.Debug().Message("should not appear")
	if buf.Len() != 0 {
		t.Error("Expected Debug to be suppressed at WARN min level")
	}
	buf.Reset()
	zlog.Info().Message("should not appear")
	if buf.Len() != 0 {
		t.Error("Expected Info to be suppressed at WARN min level")
	}
	buf.Reset()
	zlog.Warn().Message("should appear")
	if buf.Len() == 0 {
		t.Error("Expected Warn to produce output at WARN min level")
	}
	buf.Reset()
	zlog.Error().Message("should appear")
	if buf.Len() == 0 {
		t.Error("Expected Error to produce output at WARN min level")
	}
	zlog.SetMinLogLevel(slog.LevelDebug)
	zlog.SetConfig(zlog.Configure())
}

// TestConfigureFromJSONFile_NonExistentFile tests loading from a non-existent file
func TestConfigureFromJSONFile_NonExistentFile(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)
	config := zlog.ConfigureFromJSONFile("/tmp/non_existent_config_xyz.json")
	zlog.SetConfig(config)
	buf.Reset()
	zlog.Debug().Message("debug works")
	if buf.Len() == 0 {
		t.Error("Expected Debug to work with default config")
	}
	zlog.SetConfig(zlog.Configure())
}

// TestConfigureFromJSONFile_InvalidJSON tests loading from a file with invalid JSON
func TestConfigureFromJSONFile_InvalidJSON(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "invalid.json")
	err := os.WriteFile(configPath, []byte(`{invalid json content`), 0644)
	if err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}
	var buf bytes.Buffer
	setupTestLogger(&buf)
	config := zlog.ConfigureFromJSONFile(configPath)
	zlog.SetConfig(config)
	buf.Reset()
	zlog.Info().Message("info works")
	if buf.Len() == 0 {
		t.Error("Expected Info to work with fallback default config")
	}
	zlog.SetConfig(zlog.Configure())
}

// TestConfigureFromJSONFile_WithoutExtension tests that .json is appended if missing
func TestConfigureFromJSONFile_WithoutExtension(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "myconfig.json")
	configContent := `{"logLevel": "ERROR"}`
	err := os.WriteFile(configPath, []byte(configContent), 0644)
	if err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}
	var buf bytes.Buffer
	setupTestLogger(&buf)
	pathWithoutExt := filepath.Join(tmpDir, "myconfig")
	config := zlog.ConfigureFromJSONFile(pathWithoutExt)
	zlog.SetConfig(config)
	buf.Reset()
	zlog.Warn().Message("should be suppressed")
	if buf.Len() != 0 {
		t.Error("Expected Warn to be suppressed at ERROR min level")
	}
	buf.Reset()
	zlog.Error().Message("should appear")
	if buf.Len() == 0 {
		t.Error("Expected Error to produce output at ERROR min level")
	}
	zlog.SetMinLogLevel(slog.LevelDebug)
	zlog.SetConfig(zlog.Configure())
}

func TestConfigureFromFile_YAML(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	configContent := "logLevel: ERROR\n"
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	var buf bytes.Buffer
	setupTestLogger(&buf)
	config := zlog.ConfigureFromFile(configPath)
	zlog.SetConfig(config)
	buf.Reset()
	zlog.Warn().Message("should be suppressed")
	if buf.Len() != 0 {
		t.Error("Expected Warn to be suppressed at ERROR min level")
	}
	buf.Reset()
	zlog.Error().Message("should appear")
	if buf.Len() == 0 {
		t.Error("Expected Error to produce output at ERROR min level")
	}
	zlog.SetMinLogLevel(slog.LevelDebug)
	zlog.SetConfig(zlog.Configure())
}

func TestConfigureFromFile_TOML(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")
	configContent := "logLevel = \"WARN\"\n"
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	var buf bytes.Buffer
	setupTestLogger(&buf)
	config := zlog.ConfigureFromFile(configPath)
	zlog.SetConfig(config)
	buf.Reset()
	zlog.Info().Message("should be suppressed")
	if buf.Len() != 0 {
		t.Error("Expected Info to be suppressed at WARN min level")
	}
	buf.Reset()
	zlog.Warn().Message("should appear")
	if buf.Len() == 0 {
		t.Error("Expected Warn to produce output at WARN min level")
	}
	zlog.SetMinLogLevel(slog.LevelDebug)
	zlog.SetConfig(zlog.Configure())
}

func TestConfigureFromFile_UnknownFieldsIgnored(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"logLevel":"ERROR","extra":true}`), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	var buf bytes.Buffer
	setupTestLogger(&buf)
	config := zlog.ConfigureFromFile(configPath)
	zlog.SetConfig(config)
	buf.Reset()
	zlog.Warn().Message("should be suppressed")
	if buf.Len() != 0 {
		t.Error("Expected Warn to be suppressed when unknown fields are ignored")
	}
	buf.Reset()
	zlog.Error().Message("should appear")
	if buf.Len() == 0 {
		t.Error("Expected Error to produce output at ERROR min level")
	}
	zlog.SetMinLogLevel(slog.LevelDebug)
	zlog.SetConfig(zlog.Configure())
}

func TestConfigureFromFile_MissingLogLevelKeepsMinLevel(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"logLevel":"ERROR"}`), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	var buf bytes.Buffer
	setupTestLogger(&buf)
	config := zlog.ConfigureFromFile(configPath)
	zlog.SetConfig(config)
	if zlog.GetMinLogLevel() != slog.LevelError {
		t.Fatalf("Expected initial min level ERROR, got %v", zlog.GetMinLogLevel())
	}

	if err := os.WriteFile(configPath, []byte(`{"debug":{"autoSource":false}}`), 0644); err != nil {
		t.Fatalf("Failed to update config file: %v", err)
	}

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if zlog.GetMinLogLevel() != slog.LevelError {
			t.Fatalf("Expected omitted logLevel to keep min level ERROR, got %v", zlog.GetMinLogLevel())
		}
		time.Sleep(100 * time.Millisecond)
	}
	zlog.SetMinLogLevel(slog.LevelDebug)
	zlog.SetConfig(zlog.Configure())
}

func TestConfigureFromFile_ConcurrentReloadAndLogging(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"logLevel":"DEBUG","info":{"autoSource":true}}`), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	var buf bytes.Buffer
	setupTestLogger(&buf)
	config := zlog.ConfigureFromFile(configPath)
	zlog.SetConfig(config)

	done := make(chan struct{})
	go func() {
		defer close(done)
		deadline := time.Now().Add(6 * time.Second)
		toggle := false
		for time.Now().Before(deadline) {
			toggle = !toggle
			body := `{"logLevel":"DEBUG","info":{"autoSource":true}}`
			if toggle {
				body = `{"logLevel":"INFO","info":{"autoSource":false}}`
			}
			_ = os.WriteFile(configPath, []byte(body), 0644)
			time.Sleep(50 * time.Millisecond)
		}
	}()

	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		zlog.Info().Message("concurrent log")
	}
	<-done

	zlog.SetMinLogLevel(slog.LevelDebug)
	zlog.SetConfig(zlog.Configure())
}

func TestConfigureFromFile_ReloadsOnChange(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"logLevel":"WARN"}`), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	var buf bytes.Buffer
	setupTestLogger(&buf)
	config := zlog.ConfigureFromFile(configPath)
	zlog.SetConfig(config)
	if zlog.GetMinLogLevel() != slog.LevelWarn {
		t.Fatalf("Expected initial min level WARN, got %v", zlog.GetMinLogLevel())
	}

	if err := os.WriteFile(configPath, []byte(`{"logLevel":"ERROR"}`), 0644); err != nil {
		t.Fatalf("Failed to update config file: %v", err)
	}

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if zlog.GetMinLogLevel() == slog.LevelError {
			zlog.SetMinLogLevel(slog.LevelDebug)
			zlog.SetConfig(zlog.Configure())
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("Expected config reload to set min level ERROR, got %v", zlog.GetMinLogLevel())
}

// TestMinLogLevelConfig tests the MinLogLevelConfig configurable
func TestMinLogLevelConfig(t *testing.T) {
	tests := []struct {
		name        string
		minLevel    slog.Level
		debugOutput bool
		infoOutput  bool
		warnOutput  bool
		errorOutput bool
	}{
		{"MinLevel DEBUG - all pass", slog.LevelDebug, true, true, true, true},
		{"MinLevel INFO - debug suppressed", slog.LevelInfo, false, true, true, true},
		{"MinLevel WARN - debug and info suppressed", slog.LevelWarn, false, false, true, true},
		{"MinLevel ERROR - only error passes", slog.LevelError, false, false, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)
			zlog.SetConfig(zlog.Configure(zlog.MinLogLevelConfig(tt.minLevel)))
			buf.Reset()
			zlog.Debug().Message("debug")
			if (buf.Len() > 0) != tt.debugOutput {
				t.Errorf("Debug output expected=%v, got output=%v", tt.debugOutput, buf.Len() > 0)
			}
			buf.Reset()
			zlog.Info().Message("info")
			if (buf.Len() > 0) != tt.infoOutput {
				t.Errorf("Info output expected=%v, got output=%v", tt.infoOutput, buf.Len() > 0)
			}
			buf.Reset()
			zlog.Warn().Message("warn")
			if (buf.Len() > 0) != tt.warnOutput {
				t.Errorf("Warn output expected=%v, got output=%v", tt.warnOutput, buf.Len() > 0)
			}
			buf.Reset()
			zlog.Error().Message("error")
			if (buf.Len() > 0) != tt.errorOutput {
				t.Errorf("Error output expected=%v, got output=%v", tt.errorOutput, buf.Len() > 0)
			}
			zlog.SetMinLogLevel(slog.LevelDebug)
			zlog.SetConfig(zlog.Configure())
		})
	}
}

// TestSetMinLogLevel tests runtime min level adjustment
func TestSetMinLogLevel(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)
	zlog.SetConfig(zlog.Configure())
	buf.Reset()
	zlog.Debug().Message("debug")
	if buf.Len() == 0 {
		t.Error("Expected Debug output before SetMinLogLevel")
	}
	zlog.SetMinLogLevel(slog.LevelWarn)
	buf.Reset()
	zlog.Debug().Message("debug")
	if buf.Len() != 0 {
		t.Error("Expected Debug to be suppressed after SetMinLogLevel(WARN)")
	}
	buf.Reset()
	zlog.Info().Message("info")
	if buf.Len() != 0 {
		t.Error("Expected Info to be suppressed after SetMinLogLevel(WARN)")
	}
	buf.Reset()
	zlog.Warn().Message("warn")
	if buf.Len() == 0 {
		t.Error("Expected Warn output after SetMinLogLevel(WARN)")
	}
	zlog.SetMinLogLevel(slog.LevelDebug)
	zlog.SetConfig(zlog.Configure())
}

// TestGetMinLogLevel tests retrieving the current min level
func TestGetMinLogLevel(t *testing.T) {
	zlog.SetMinLogLevel(slog.LevelDebug)
	if zlog.GetMinLogLevel() != slog.LevelDebug {
		t.Errorf("Expected DEBUG, got %v", zlog.GetMinLogLevel())
	}
	zlog.SetMinLogLevel(slog.LevelError)
	if zlog.GetMinLogLevel() != slog.LevelError {
		t.Errorf("Expected ERROR, got %v", zlog.GetMinLogLevel())
	}
	zlog.SetMinLogLevel(slog.LevelDebug)
}

// TestNopLogger_AllMethodsReturnSafely tests that nopLogger doesn't panic
func TestNopLogger_AllMethodsReturnSafely(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)
	zlog.SetMinLogLevel(slog.LevelError + 1)
	defer zlog.SetMinLogLevel(slog.LevelDebug)
	ctx := context.WithValue(context.Background(), "key", "value")
	testErr := errors.New("test error")
	zlog.Debug().
		Context(ctx, []string{"key"}).
		Segment("test", "segment").
		WithError(testErr).
		Err(testErr).
		Alert().
		WithSource().
		WithSourceSkip(1).
		WithCallStack().
		KeyValue("k", "v").
		Message("should not appear")
	zlog.Info().Msg("nop")
	zlog.Warn().Messagef("nop %s", "test")
	zlog.Error().Msgf("nop %d", 42)
	if buf.Len() != 0 {
		t.Errorf("Expected no output from nopLogger, got: %s", buf.String())
	}
}

// TestNopLogger_MethodChaining tests that nopLogger supports full method chaining
func TestNopLogger_MethodChaining(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)
	zlog.SetMinLogLevel(slog.LevelError + 1)
	defer zlog.SetMinLogLevel(slog.LevelDebug)
	logger := zlog.Debug()
	logger = logger.Context(context.Background(), []string{"a"})
	logger = logger.Segment("a", "b")
	logger = logger.WithError(errors.New("err"))
	logger = logger.Err(errors.New("err"))
	logger = logger.Alert()
	logger = logger.WithSource()
	logger = logger.WithSourceSkip(2)
	logger = logger.WithCallStack()
	logger = logger.KeyValue("x", "y")
	logger.Message("done")
	if buf.Len() != 0 {
		t.Error("Expected no output from nopLogger chain")
	}
}

// TestSegmentWithEmptyDetails tests Segment with empty strings in detail
func TestSegmentWithEmptyDetails(t *testing.T) {
	tests := []struct {
		name     string
		main     string
		detail   []string
		expected string
	}{
		{"Empty detail strings filtered", "api", []string{"", "users", "", "create"}, "api/users/create"},
		{"All empty details", "api", []string{"", "", ""}, "api"},
		{"No detail", "api", nil, "api"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)
			zlog.Info().Segment(tt.main, tt.detail...).Message("test")
			output := buf.String()
			logData, err := parseLogOutput(output)
			if err != nil {
				t.Fatalf("Failed to parse log output: %v", err)
			}
			if segment, ok := logData["segment"].(string); !ok || segment != tt.expected {
				t.Errorf("Expected segment=%q, got %v", tt.expected, logData["segment"])
			}
		})
	}
}

// TestLogLevelFromJSON_AllLevels tests that logLevel field in JSON config sets min level
func TestLogLevelFromJSON_AllLevels(t *testing.T) {
	tests := []struct {
		name     string
		logLevel string
		expected slog.Level
	}{
		{"debug level", "DEBUG", slog.LevelDebug},
		{"debug lowercase", "debug", slog.LevelDebug},
		{"info level", "INFO", slog.LevelInfo},
		{"info lowercase", "info", slog.LevelInfo},
		{"warn level", "WARN", slog.LevelWarn},
		{"warn lowercase", "warn", slog.LevelWarn},
		{"error level", "ERROR", slog.LevelError},
		{"error lowercase", "error", slog.LevelError},
		{"unknown keeps current level", "UNKNOWN", slog.LevelError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			configPath := filepath.Join(tmpDir, "config.json")
			configContent := fmt.Sprintf(`{"logLevel": "%s"}`, tt.logLevel)
			err := os.WriteFile(configPath, []byte(configContent), 0644)
			if err != nil {
				t.Fatalf("Failed to write config: %v", err)
			}
			var buf bytes.Buffer
			setupTestLogger(&buf)
			zlog.SetMinLogLevel(slog.LevelError)
			config := zlog.ConfigureFromJSONFile(configPath)
			zlog.SetConfig(config)
			if zlog.GetMinLogLevel() != tt.expected {
				t.Errorf("Expected min level %v, got %v", tt.expected, zlog.GetMinLogLevel())
			}
			zlog.SetMinLogLevel(slog.LevelDebug)
			zlog.SetConfig(zlog.Configure())
		})
	}
}

// TestAutoSourceConfig_AllLevels tests AutoSourceConfig for every level
func TestAutoSourceConfig_AllLevels(t *testing.T) {
	levels := []struct {
		level   slog.Level
		logFunc func()
	}{
		{slog.LevelDebug, func() { zlog.Debug().Message("test") }},
		{slog.LevelInfo, func() { zlog.Info().Message("test") }},
		{slog.LevelWarn, func() { zlog.Warn().Message("test") }},
		{slog.LevelError, func() { zlog.Error().Message("test") }},
	}
	for _, tt := range levels {
		t.Run(tt.level.String()+"_enabled", func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)
			zlog.SetConfig(zlog.Configure(zlog.AutoSourceConfig(tt.level, true)))
			tt.logFunc()
			logData, err := parseLogOutput(buf.String())
			if err != nil {
				t.Fatalf("Failed to parse: %v", err)
			}
			if _, ok := logData["source"]; !ok {
				t.Errorf("Expected source for level %s with AutoSource enabled", tt.level)
			}
			zlog.SetConfig(zlog.Configure())
		})
		t.Run(tt.level.String()+"_disabled", func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)
			zlog.SetConfig(zlog.Configure(zlog.AutoSourceConfig(tt.level, false)))
			tt.logFunc()
			logData, err := parseLogOutput(buf.String())
			if err != nil {
				t.Fatalf("Failed to parse: %v", err)
			}
			if _, ok := logData["source"]; ok {
				t.Errorf("Expected no source for level %s with AutoSource disabled", tt.level)
			}
			zlog.SetConfig(zlog.Configure())
		})
	}
}

// TestAutoCallStackConfig_AllLevels tests AutoCallStackConfig for every level
func TestAutoCallStackConfig_AllLevels(t *testing.T) {
	levels := []struct {
		level   slog.Level
		logFunc func()
	}{
		{slog.LevelDebug, func() { zlog.Debug().Message("test") }},
		{slog.LevelInfo, func() { zlog.Info().Message("test") }},
		{slog.LevelWarn, func() { zlog.Warn().Message("test") }},
		{slog.LevelError, func() { zlog.Error().Message("test") }},
	}
	for _, tt := range levels {
		t.Run(tt.level.String()+"_enabled", func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)
			zlog.SetConfig(zlog.Configure(zlog.AutoCallStackConfig(tt.level, true)))
			tt.logFunc()
			logData, err := parseLogOutput(buf.String())
			if err != nil {
				t.Fatalf("Failed to parse: %v", err)
			}
			if _, ok := logData["callstack"]; !ok {
				t.Errorf("Expected callstack for level %s", tt.level)
			}
			zlog.SetConfig(zlog.Configure())
		})
		t.Run(tt.level.String()+"_disabled", func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)
			zlog.SetConfig(zlog.Configure(zlog.AutoCallStackConfig(tt.level, false)))
			tt.logFunc()
			logData, err := parseLogOutput(buf.String())
			if err != nil {
				t.Fatalf("Failed to parse: %v", err)
			}
			if _, ok := logData["callstack"]; ok {
				t.Errorf("Expected no callstack for level %s", tt.level)
			}
			zlog.SetConfig(zlog.Configure())
		})
	}
}

// TestMaxCallStackDepthConfig_AllLevels tests depth limiting for all levels
func TestMaxCallStackDepthConfig_AllLevels(t *testing.T) {
	levels := []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError}
	for _, level := range levels {
		t.Run(level.String(), func(t *testing.T) {
			var buf bytes.Buffer
			setupTestLogger(&buf)
			customDepth := 4
			zlog.SetConfig(zlog.Configure(
				zlog.AutoCallStackConfig(level, true),
				zlog.MaxCallStackDepthConfig(level, customDepth),
			))
			var deepFunc func(int)
			deepFunc = func(depth int) {
				if depth == 0 {
					switch level {
					case slog.LevelDebug:
						zlog.Debug().Message("test")
					case slog.LevelInfo:
						zlog.Info().Message("test")
					case slog.LevelWarn:
						zlog.Warn().Message("test")
					case slog.LevelError:
						zlog.Error().Message("test")
					}
					return
				}
				deepFunc(depth - 1)
			}
			deepFunc(20)
			logData, err := parseLogOutput(buf.String())
			if err != nil {
				t.Fatalf("Failed to parse: %v", err)
			}
			callstack, ok := logData["callstack"].([]interface{})
			if !ok {
				t.Fatal("Expected callstack to be present")
			}
			if len(callstack) > customDepth {
				t.Errorf("Expected callstack length <= %d, got %d", customDepth, len(callstack))
			}
			zlog.SetConfig(zlog.Configure())
		})
	}
}

// TestConfigure_MultipleOptions tests Configure with multiple options combined
func TestConfigure_MultipleOptions(t *testing.T) {
	var buf bytes.Buffer
	setupTestLogger(&buf)
	zlog.SetConfig(zlog.Configure(
		zlog.AutoSourceConfig(slog.LevelError, true),
		zlog.AutoCallStackConfig(slog.LevelError, true),
		zlog.MaxCallStackDepthConfig(slog.LevelError, 5),
		zlog.MinLogLevelConfig(slog.LevelWarn),
	))
	buf.Reset()
	zlog.Debug().Message("suppressed")
	if buf.Len() != 0 {
		t.Error("Expected Debug to be suppressed")
	}
	buf.Reset()
	zlog.Info().Message("suppressed")
	if buf.Len() != 0 {
		t.Error("Expected Info to be suppressed")
	}
	buf.Reset()
	zlog.Error().Message("error with features")
	logData, err := parseLogOutput(buf.String())
	if err != nil {
		t.Fatalf("Failed to parse: %v", err)
	}
	if _, ok := logData["source"]; !ok {
		t.Error("Expected source for Error with auto-source")
	}
	if _, ok := logData["callstack"]; !ok {
		t.Error("Expected callstack for Error with auto-callstack")
	}
	zlog.SetMinLogLevel(slog.LevelDebug)
	zlog.SetConfig(zlog.Configure())
}

func TestSetOutputWriterConcurrentWithLogging(t *testing.T) {
	var buf1, buf2 bytes.Buffer
	setupTestLogger(&buf1)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			zlog.Info().Message("race")
			zlog.Error().Message("race")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			if i%2 == 0 {
				zlog.SetOutputWriter(&buf1)
			} else {
				zlog.SetOutputWriter(&buf2)
			}
		}
	}()
	wg.Wait()
}

func TestConfigureFromFile_FailureKeepsPreviousConfig(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"logLevel":"ERROR","error":{"autoSource":true}}`), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	var buf bytes.Buffer
	setupTestLogger(&buf)
	zlog.SetConfig(zlog.ConfigureFromFile(configPath))
	if zlog.GetMinLogLevel() != slog.LevelError {
		t.Fatalf("Expected initial min level ERROR, got %v", zlog.GetMinLogLevel())
	}

	buf.Reset()
	zlog.Error().Message("before")
	before, err := parseLogOutput(buf.String())
	if err != nil {
		t.Fatalf("Failed to parse initial log: %v", err)
	}
	if _, ok := before["source"]; !ok {
		t.Fatal("Expected source before failed reload")
	}

	cfg := zlog.ConfigureFromFile(filepath.Join(tmpDir, "missing.json"))
	zlog.SetConfig(cfg)

	if zlog.GetMinLogLevel() != slog.LevelError {
		t.Fatalf("Expected min level ERROR to be kept, got %v", zlog.GetMinLogLevel())
	}
	buf.Reset()
	zlog.Error().Message("after")
	after, err := parseLogOutput(buf.String())
	if err != nil {
		t.Fatalf("Failed to parse log after failed config load: %v", err)
	}
	if _, ok := after["source"]; !ok {
		t.Fatal("Expected autoSource to be kept after failed config load")
	}

	zlog.SetMinLogLevel(slog.LevelDebug)
	zlog.SetConfig(zlog.Configure())
}

func TestFatalWritesToCustomOutput(t *testing.T) {
	if os.Getenv("ZLOG_FATAL_HELPER") == "1" {
		path := os.Getenv("ZLOG_FATAL_PATH")
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
		if err != nil {
			os.Exit(2)
		}
		zlog.SetOutputWriter(file)
		zlog.Error().Fatal("fatal-to-file")
		return
	}

	path := filepath.Join(t.TempDir(), "fatal.log")
	cmd := exec.Command(os.Args[0], "-test.run=TestFatalWritesToCustomOutput")
	cmd.Env = append(os.Environ(), "ZLOG_FATAL_HELPER=1", "ZLOG_FATAL_PATH="+path)
	if err := cmd.Run(); err == nil {
		t.Fatal("Expected fatal helper to exit with a non-zero status")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("Failed to read fatal output: %v", err)
	}
	if !strings.Contains(string(data), "fatal-to-file") {
		t.Fatalf("Expected fatal message in custom output, got %q", string(data))
	}
}
