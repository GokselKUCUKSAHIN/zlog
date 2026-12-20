package zlog

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/GokselKUCUKSAHIN/pole"
)

type ZLogger interface {
	Context(ctx context.Context, keys []string) ZLogger
	Segment(mainSegment string, detail ...string) ZLogger
	WithError(err error) ZLogger
	Err(err error) ZLogger
	Alert() ZLogger
	WithSource() ZLogger
	WithSourceSkip(skip int) ZLogger
	WithCallStack() ZLogger
	KeyValue(key, value string) ZLogger
	Message(message string)
	Msg(message string)
	Messagef(format string, args ...any)
	Msgf(format string, args ...any)
	Fatal(message string)
	Fatalf(format string, args ...any)
}

type zlogImpl struct {
	logger            *slog.Logger
	attrs             []any
	maxCallStackDepth int
}

// levelConfig holds configuration for a specific log level
type levelConfig struct {
	AutoSource        bool `json:"autoSource" yaml:"autoSource" toml:"autoSource"`                      // Automatically add source information
	AutoCallStack     bool `json:"autoCallStack" yaml:"autoCallStack" toml:"autoCallStack"`             // Automatically add call stack information
	MaxCallStackDepth int  `json:"maxCallStackDepth" yaml:"maxCallStackDepth" toml:"maxCallStackDepth"` // Max call stack depth (0 = use default)
}

// logConfig holds global configuration for automatic features
type logConfig struct {
	minLevel    slog.Level
	minLevelSet bool
	LogLevel    string      `json:"logLevel" yaml:"logLevel" toml:"logLevel" onChange:"ApplyFromFile"` // Configuration for LogLevel level (default INFO)
	Debug       levelConfig `json:"debug" yaml:"debug" toml:"debug" onChange:"ApplyFromFile"`          // Configuration for Debug level (default MaxCallStackDepth: 20)
	Info        levelConfig `json:"info" yaml:"info" toml:"info" onChange:"ApplyFromFile"`             // Configuration for Info level (default MaxCallStackDepth: 5)
	Warn        levelConfig `json:"warn" yaml:"warn" toml:"warn" onChange:"ApplyFromFile"`             // Configuration for Warn level (default MaxCallStackDepth: 5)
	Error       levelConfig `json:"error" yaml:"error" toml:"error" onChange:"ApplyFromFile"`          // Configuration for Error level (default MaxCallStackDepth: 10)
}

func (c *logConfig) ApplyFromFile() {
	configWatchMu.Lock()
	if activeConfigReader == nil {
		configWatchMu.Unlock()
		return
	}

	current := activeConfigReader.Current()
	if current == nil || !sameFileConfig(*c, *current) {
		configWatchMu.Unlock()
		return
	}

	next := *c
	if sameFileConfig(snapshotConfig(), next) {
		configWatchMu.Unlock()
		return
	}
	SetConfig(next)
	path := activeConfigPath
	configWatchMu.Unlock()

	currentInfoLogger().Info("config reloaded", slog.String("segment", "zlog/ConfigureFromFile"), slog.String("file", path))
}

func snapshotConfig() logConfig {
	if cfg := globalConfig.Load(); cfg != nil {
		return *cfg
	}
	return logConfig{}
}

func configWatchError(path string, err error) {
	currentWarnLogger().Warn("an error occurred while reloading zlog config file. Previous configurations kept", slog.String("segment", "zlog/ConfigureFromFile"), slog.String("file", path), slog.String("error_msg", err.Error()))
}

func currentLogger(level slog.Level) *slog.Logger {
	loggerMu.RLock()
	defer loggerMu.RUnlock()
	switch level {
	case slog.LevelDebug:
		return debugLogger
	case slog.LevelInfo:
		return infoLogger
	case slog.LevelWarn:
		return warnLogger
	default:
		return errorLogger
	}
}

func currentInfoLogger() *slog.Logger {
	return currentLogger(slog.LevelInfo)
}

func currentWarnLogger() *slog.Logger {
	return currentLogger(slog.LevelWarn)
}

func preservedConfig() logConfig {
	cfg := snapshotConfig()
	cfg.LogLevel = ""
	cfg.minLevel = globalMinLevel.Level()
	cfg.minLevelSet = true
	return cfg
}

func startConfigReader(configPath string) (*pole.FileReader[logConfig], error) {
	return pole.Read[logConfig](
		configPath,
		pole.WithUnknownFields[logConfig](),
		pole.WithErrorHandler[logConfig](configWatchError),
	)
}

func sameFileConfig(a, b logConfig) bool {
	return a.LogLevel == b.LogLevel && a.Debug == b.Debug && a.Info == b.Info && a.Warn == b.Warn && a.Error == b.Error
}

type Configurable = func(config *logConfig)

type nopLogger struct{}

var nopLog ZLogger = &nopLogger{}

func (n *nopLogger) Context(_ context.Context, _ []string) ZLogger { return n }
func (n *nopLogger) Segment(_ string, _ ...string) ZLogger         { return n }
func (n *nopLogger) WithError(_ error) ZLogger                     { return n }
func (n *nopLogger) Err(_ error) ZLogger                           { return n }
func (n *nopLogger) Alert() ZLogger                                { return n }
func (n *nopLogger) WithSource() ZLogger                           { return n }
func (n *nopLogger) WithSourceSkip(_ int) ZLogger                  { return n }
func (n *nopLogger) WithCallStack() ZLogger                        { return n }
func (n *nopLogger) KeyValue(_, _ string) ZLogger                  { return n }
func (n *nopLogger) Message(_ string)                              {}
func (n *nopLogger) Msg(_ string)                                  {}
func (n *nopLogger) Messagef(_ string, _ ...any)                   {}
func (n *nopLogger) Msgf(_ string, _ ...any)                       {}
func (n *nopLogger) Fatal(_ string)                                { os.Exit(1) }
func (n *nopLogger) Fatalf(_ string, _ ...any)                     { os.Exit(1) }

func Configure(configs ...Configurable) logConfig {
	conf := logConfig{}
	for _, configFunc := range configs {
		configFunc(&conf)
	}
	return conf
}

// ConfigureFromJSONFile loads configuration from a JSON file and watches it for changes.
// If the path has no .json suffix, .json is appended.
func ConfigureFromJSONFile(configPath string) logConfig {
	if !strings.HasSuffix(configPath, ".json") {
		configPath += ".json"
	}
	return ConfigureFromFile(configPath)
}

// ConfigureFromFile loads configuration from a JSON, YAML, or TOML file and watches it for changes.
// The file format is selected from the path extension: .json, .yaml, .yml, or .toml.
// On read or parse failure, the previously applied configuration is returned and any existing watcher is left running.
func ConfigureFromFile(configPath string) logConfig {
	reader, err := startConfigReader(configPath)
	if err != nil {
		currentWarnLogger().Warn("an error occurred while reading zlog config file. Previous configurations kept", slog.String("segment", "zlog/ConfigureFromFile"), slog.String("file", configPath), slog.String("error_msg", err.Error()))
		return preservedConfig()
	}

	conf := reader.Current()
	if conf == nil {
		reader.Close()
		currentWarnLogger().Warn("an error occurred while reading zlog config file. Previous configurations kept", slog.String("segment", "zlog/ConfigureFromFile"), slog.String("file", configPath), slog.String("error_msg", "config reader returned no values"))
		return preservedConfig()
	}

	configWatchMu.Lock()
	prevReader := activeConfigReader
	activeConfigReader = reader
	activeConfigPath = configPath
	configWatchMu.Unlock()
	if prevReader != nil {
		prevReader.Close()
	}
	return *conf
}

// StopConfigWatch stops watching the active configuration file.
// The last applied configuration remains in effect.
func StopConfigWatch() {
	configWatchMu.Lock()
	defer configWatchMu.Unlock()
	if activeConfigReader != nil {
		activeConfigReader.Close()
		activeConfigReader = nil
		activeConfigPath = ""
	}
}

func AutoSourceConfig(level slog.Level, autoSource bool) Configurable {
	return func(config *logConfig) {
		switch level {
		case slog.LevelDebug:
			config.Debug.AutoSource = autoSource
		case slog.LevelInfo:
			config.Info.AutoSource = autoSource
		case slog.LevelWarn:
			config.Warn.AutoSource = autoSource
		case slog.LevelError:
			config.Error.AutoSource = autoSource
		}
	}
}

func AutoCallStackConfig(level slog.Level, autoCallStack bool) Configurable {
	return func(config *logConfig) {
		switch level {
		case slog.LevelDebug:
			config.Debug.AutoCallStack = autoCallStack
		case slog.LevelInfo:
			config.Info.AutoCallStack = autoCallStack
		case slog.LevelWarn:
			config.Warn.AutoCallStack = autoCallStack
		case slog.LevelError:
			config.Error.AutoCallStack = autoCallStack
		}
	}
}

// MinLogLevelConfig sets the minimum log level. Levels below this are silently dropped.
// Use SetMinLogLevel for runtime updates without rebuilding the full config.
func MinLogLevelConfig(level slog.Level) Configurable {
	return func(config *logConfig) {
		config.minLevel = level
		config.minLevelSet = true
	}
}

func MaxCallStackDepthConfig(level slog.Level, maxDepth int) Configurable {
	return func(config *logConfig) {
		switch level {
		case slog.LevelDebug:
			config.Debug.MaxCallStackDepth = maxDepth
		case slog.LevelInfo:
			config.Info.MaxCallStackDepth = maxDepth
		case slog.LevelWarn:
			config.Warn.MaxCallStackDepth = maxDepth
		case slog.LevelError:
			config.Error.MaxCallStackDepth = maxDepth
		}
	}
}

var (
	globalMinLevel slog.LevelVar

	debugLogger        *slog.Logger
	infoLogger         *slog.Logger
	warnLogger         *slog.Logger
	errorLogger        *slog.Logger
	globalConfig       atomic.Pointer[logConfig]
	logOutput          io.Writer = os.Stdout // Can be overridden for testing
	activeConfigReader *pole.FileReader[logConfig]
	activeConfigPath   string
	configWatchMu      sync.Mutex
	loggerMu           sync.RWMutex

	// Default call stack depths for each log level
	defaultCallStackDepths = map[slog.Level]int{
		slog.LevelDebug: 20,
		slog.LevelInfo:  5,
		slog.LevelWarn:  5,
		slog.LevelError: 10,
	}
)

// initializeLoggers creates all loggers with the current logOutput
func initializeLoggers() {
	debugLogger = initNewSlog(slog.LevelDebug)
	infoLogger = initNewSlog(slog.LevelInfo)
	warnLogger = initNewSlog(slog.LevelWarn)
	errorLogger = initNewSlog(slog.LevelError)
}

func init() {
	globalMinLevel.Set(slog.LevelDebug) // default: all levels pass
	empty := logConfig{}
	globalConfig.Store(&empty)
	initializeLoggers()
}

func initNewSlog(customLevel slog.Level) *slog.Logger {
	replaceAttr := func(groups []string, attr slog.Attr) slog.Attr {
		switch attr.Key {
		case "time":
			return slog.String("time", attr.Value.Time().Format(time.RFC3339))
		case "level":
			return slog.String("level", customLevel.String())
		}
		return attr
	}
	jsonHandler := slog.NewJSONHandler(logOutput, &slog.HandlerOptions{
		AddSource:   false,
		ReplaceAttr: replaceAttr,
	})
	return slog.New(jsonHandler)
}

// SetConfig configures global auto-features for all loggers.
// This should be called once in main() to set the desired automatic behaviors.
//
// Example:
//
// zlog.SetConfig(zlog.Configure(
//
//	zlog.AutoSourceConfig(slog.LevelError, true),
//	zlog.AutoCallStackConfig(slog.LevelError, true),
//	zlog.MaxCallStackDepthConfig(slog.LevelError, 8),
//	zlog.AutoSourceConfig(slog.LevelWarn, true),
//	zlog.AutoSourceConfig(slog.LevelInfo, true),
//	zlog.AutoSourceConfig(slog.LevelDebug, true),
//	zlog.AutoCallStackConfig(slog.LevelDebug, true),
//	zlog.MaxCallStackDepthConfig(slog.LevelDebug, 12),
//
// ))
func SetConfig(config logConfig) {
	cfg := config
	globalConfig.Store(&cfg)
	if config.minLevelSet {
		globalMinLevel.Set(config.minLevel)
	}
	if config.LogLevel != "" {
		level, ok := parseLogInfo(config.LogLevel)
		if !ok {
			currentWarnLogger().Warn("invalid zlog logLevel. Previous minimum log level kept", slog.String("segment", "zlog/SetConfig"), slog.String("logLevel", config.LogLevel))
			return
		}
		globalMinLevel.Set(level)
	}
}

// SetMinLogLevel updates the minimum log level at runtime. Goroutine-safe.
// Levels below this value are silently dropped without any allocation.
func SetMinLogLevel(level slog.Level) {
	globalMinLevel.Set(level)
}

// GetMinLogLevel returns the current minimum log level.
func GetMinLogLevel() slog.Level {
	return globalMinLevel.Level()
}

// SetOutputWriter sets the output writer for all loggers.
// This allows redirecting log output to files, network connections, or any io.Writer.
// By default, logs are written to os.Stdout.
//
// Example:
//
//	// Write to a file
//	file, err := os.OpenFile("app.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer file.Close()
//	zlog.SetOutputWriter(file)
//
//	// Write to multiple destinations
//	multiWriter := io.MultiWriter(os.Stdout, file)
//	zlog.SetOutputWriter(multiWriter)
func SetOutputWriter(writer io.Writer) {
	loggerMu.Lock()
	defer loggerMu.Unlock()
	logOutput = writer
	initializeLoggers()
}

// Debug returns a new logger instance at Debug level.
// Debug level is used for detailed troubleshooting and development information.
// The call stack depth is configurable (default: 20) for comprehensive debugging.
//
// Example:
//
//	Debug().Message("Processing item details")
//	// Output: {"level":"debug","time":"2024-03-07T10:00:00Z","message":"Processing item details"}
func Debug() ZLogger {
	if slog.LevelDebug < globalMinLevel.Level() {
		return nopLog
	}
	level := slog.LevelDebug
	z := &zlogImpl{
		logger:            currentLogger(level),
		maxCallStackDepth: getMaxCallStackDepth(level),
	}
	return z.applyAutoFeatures(level)
}

// Info returns a new logger instance at Info level.
// Info level is used for general operational entries about what's going on inside the application.
// The call stack depth is configurable (default: 5) for basic tracing.
//
// Example:
//
//	Info().Message("Application started successfully")
//	// Output: {"level":"info","time":"2024-03-07T10:00:00Z","message":"Application started successfully"}
func Info() ZLogger {
	if slog.LevelInfo < globalMinLevel.Level() {
		return nopLog
	}
	level := slog.LevelInfo
	z := &zlogImpl{
		logger:            currentLogger(level),
		maxCallStackDepth: getMaxCallStackDepth(level),
	}
	return z.applyAutoFeatures(level)
}

// Warn returns a new logger instance at Warn level.
// Warn level is used for potentially harmful situations and recoverable errors.
// The call stack depth is configurable (default: 5) for basic tracing.
//
// Example:
//
//	Warn().Message("High memory usage detected")
//	// Output: {"level":"warn","time":"2024-03-07T10:00:00Z","message":"High memory usage detected"}
func Warn() ZLogger {
	if slog.LevelWarn < globalMinLevel.Level() {
		return nopLog
	}
	level := slog.LevelWarn
	z := &zlogImpl{
		logger:            currentLogger(level),
		maxCallStackDepth: getMaxCallStackDepth(level),
	}
	return z.applyAutoFeatures(level)
}

// Error returns a new logger instance at Error level.
// Error level is used for errors that should be investigated.
// The call stack depth is configurable (default: 10) for detailed error tracing.
//
// Example:
//
//	Error().Error(err).Message("Failed to process request")
//	// Output: {"level":"error","time":"2024-03-07T10:00:00Z","error_msg":"connection refused","message":"Failed to process request"}
func Error() ZLogger {
	if slog.LevelError < globalMinLevel.Level() {
		return nopLog
	}
	level := slog.LevelError
	z := &zlogImpl{
		logger:            currentLogger(level),
		maxCallStackDepth: getMaxCallStackDepth(level),
	}
	return z.applyAutoFeatures(level)
}

// Panic immediately panics with the given message.
// This should be used only in unrecoverable situations where the application must stop immediately.
//
// Example:
//
//	Panic("Critical configuration missing")
//	// Panics with message: "Critical configuration missing"
func Panic(message string) {
	panic(message)
}

// Panicf immediately panics with the formatted message.
// This should be used only in unrecoverable situations where the application must stop immediately.
//
// Example:
//
//	Panicf("Critical configuration missing: %s", "database credentials")
//	// Panics with message: "Critical configuration missing: database credentials"
func Panicf(format string, args ...any) {
	panic(fmt.Sprintf(format, args...))
}

// Context adds context key-value pairs to the log entry.
// It extracts values from the provided context using the specified keys.
// If a key doesn't exist in the context, it's ignored and the log entry remains unchanged.
//
// Example:
//
//	ctx := context.WithValue(context.Background(), "userID", "12345")
//	ctx = context.WithValue(ctx, "requestID", "req-abc-123")
//	Info().Context(ctx, []string{"userID", "requestID", "nonexistent"}).Message("User action")
//	// Output: {"level":"info","time":"2024-03-07T10:00:00Z","app_ctx":{"userID":"12345","requestID":"req-abc-123"},"message":"User action"}
func (z *zlogImpl) Context(ctx context.Context, keys []string) ZLogger {
	contextMap := make(map[string]any, len(keys))
	for _, key := range keys {
		value := ctx.Value(key)
		if value != nil {
			contextMap[key] = value
		}
	}
	if len(contextMap) == 0 {
		return z
	}
	return z.appendAttr(slog.Any("app_ctx", contextMap))
}

// KeyValue adds a custom key-value pair to the log entry.
// This method is useful for adding arbitrary string metadata to the log.
//
// Example:
//
//	Info().KeyValue("server", "prod-1").KeyValue("region", "eu-west").Message("Server status")
//	// Output: {"level":"info","time":"2024-03-07T10:00:00Z","server":"prod-1","region":"eu-west","message":"Server status"}
func (z *zlogImpl) KeyValue(key, value string) ZLogger {
	return z.appendAttr(slog.String(key, value))
}

// Segment adds a hierarchical path to the log entry.
// Paths help categorize logs by application area, component, or processing stage.
// Multiple detail segments are joined with "/" to create a hierarchical path structure.
// Empty strings in detail segments are filtered out to avoid double slashes.
//
// Example:
//
//	Info().Segment("api", "users", "create").Message("New user registration")
//	// Output: {"level":"info","time":"2024-03-07T10:00:00Z","segment":"api/users/create","message":"New user registration"}
func (z *zlogImpl) Segment(mainSegment string, detail ...string) ZLogger {
	if len(detail) > 0 {
		validDetails := make([]string, 0, len(detail))
		for _, d := range detail {
			if len(d) > 0 {
				validDetails = append(validDetails, d)
			}
		}
		if len(validDetails) > 0 {
			mainSegment += "/" + strings.Join(validDetails, "/")
		}
	}
	return z.appendAttr(slog.String("segment", mainSegment))
}

// WithError adds error information to the log entry.
// It extracts the error message and adds it as 'error_msg' field.
// If the error implements additional interfaces (like stack traces),
// only the Error() string is captured.
//
// Example:
//
//	err := errors.New("connection timeout")
//	Error().WithError(err).Message("Database operation failed")
//	// Output: {"level":"error","time":"2024-03-07T10:00:00Z","error_msg":"connection timeout","message":"Database operation failed"}
func (z *zlogImpl) WithError(err error) ZLogger {
	if err == nil {
		return z
	}
	return z.appendAttr(slog.String("error_msg", err.Error()))
}

// Err is an alias for WithError.
// It provides a shorter method name for convenience.
//
// Example:
//
//	err := errors.New("connection timeout")
//	Error().Err(err).Message("Database operation failed")
//	// Output: {"level":"error","time":"2024-03-07T10:00:00Z","error_msg":"connection timeout","message":"Database operation failed"}
func (z *zlogImpl) Err(err error) ZLogger {
	if err == nil {
		return z
	}
	return z.appendAttr(slog.String("error_msg", err.Error()))
}

// WithSource adds the caller's information to the log entry.
// It includes the calling function's name, file path, and line number.
// This is useful for debugging and tracing the exact origin of log messages.
//
// Example:
//
//	Info().WithSource().Message("Processing payment")
//	// Output: {"level":"info","time":"2024-03-07T10:00:00Z","source":"payment.ProcessTransaction @ /app/payment.go:42","message":"Processing payment"}
func (z *zlogImpl) WithSource() ZLogger {
	source, ok := getSourceString(2)
	if !ok {
		return z
	}
	return z.appendAttr(slog.String("source", source))
}

// WithSourceSkip adds the caller's information to the log entry.
// It includes the calling function's name, file path, and line number.
// This is useful for debugging and tracing the exact origin of log messages.
//
// Example:
//
//	Info().WithSourceSkip(3).Message("Processing payment")
//	// Output: {"level":"info","time":"2024-03-07T10:00:00Z","source":"payment.ProcessTransaction @ /app/payment.go:42","message":"Processing payment"}
func (z *zlogImpl) WithSourceSkip(skip int) ZLogger {
	source, ok := getSourceString(2 + skip)
	if !ok {
		return z
	}
	return z.appendAttr(slog.String("source", source))
}

// WithCallStack adds the call stack information to the log entry.
// The depth of the stack trace depends on the logger's maxCallStackDepth setting
// which can be configured globally (defaults: Debug=20, Error=10, Info/Warn=5).
// The trace stops when it reaches the main function or the maximum depth.
//
// Example:
//
//	Error().WithCallStack().Message("Unexpected error")
//	// Output: {"level":"error","time":"2024-03-07T10:00:00Z","callstack":["app.ProcessOrder @ /app/order.go:42","app.HandleRequest @ /app/handler.go:123","main.main @ /app/main.go:15"],"message":"Unexpected error"}
func (z *zlogImpl) WithCallStack() ZLogger {
	callStack := make([]string, 0)
	for skip := 2; skip < z.maxCallStackDepth; skip++ {
		current, ok := getSourceString(skip)
		if !ok {
			continue
		}
		callStack = append(callStack, current)
		if strings.HasPrefix(current, "#main.main") {
			break
		}
	}
	return z.appendAttr(slog.Any("callstack", callStack))
}

// Alert marks the log entry as requiring immediate attention.
// This adds an 'alert' boolean field that can be used for filtering
// or triggering notifications in log management systems.
//
// Example:
//
//	Error().Alert().Message("System running out of disk space")
//	// Output: {"level":"error","time":"2024-03-07T10:00:00Z","alert":true,"message":"System running out of disk space"}
func (z *zlogImpl) Alert() ZLogger {
	return z.appendAttr(slog.Bool("alert", true))
}

// Message emits the log entry with the given message.
// This is a terminal operation that writes the log entry with all accumulated attributes.
// After calling Message, the logger instance should not be reused.
//
// Example:
//
//	Info().KeyValue("status", "healthy").Message("Health check completed")
//	// Output: {"level":"info","time":"2024-03-07T10:00:00Z","status":"healthy","message":"Health check completed"}
func (z *zlogImpl) Message(message string) {
	z.logger.Info(message, z.attrs...)
}

// Msg is an alias for Message.
// It provides a shorter method name for convenience while maintaining the same functionality.
//
// Example:
//
//	Info().KeyValue("status", "healthy").Msg("Health check completed")
//	// Output: {"level":"info","time":"2024-03-07T10:00:00Z","status":"healthy","message":"Health check completed"}
func (z *zlogImpl) Msg(message string) {
	z.logger.Info(message, z.attrs...)
}

// Messagef emits the log entry with a formatted message.
// This is a terminal operation that formats the message using fmt.Sprintf
// and writes the log entry with all accumulated attributes.
//
// Example:
//
//	Info().Messagef("Processed %d items in %v", 100, time.Second*2)
//	// Output: {"level":"info","time":"2024-03-07T10:00:00Z","message":"Processed 100 items in 2s"}
func (z *zlogImpl) Messagef(format string, args ...any) {
	z.logger.Info(fmt.Sprintf(format, args...), z.attrs...)
}

// Msgf is an alias for Messagef.
// It provides a shorter method name for convenience while maintaining the same functionality.
//
// Example:
//
//	Info().Msgf("Processed %d items in %v", 100, time.Second*2)
//	// Output: {"level":"info","time":"2024-03-07T10:00:00Z","message":"Processed 100 items in 2s"}
func (z *zlogImpl) Msgf(format string, args ...any) {
	z.logger.Info(fmt.Sprintf(format, args...), z.attrs...)
}

// Fatal logs the message at error level and then terminates the program with exit code 1.
// This is a terminal operation that should be used only when the application cannot continue running.
// After calling Fatal, the program will exit immediately.
// The method ensures that the log message is written to the output before exiting.
// Note: Deferred functions will NOT be executed as os.Exit(1) is called directly.
//
// Example:
//
//	Error().Fatal("Failed to initialize database connection")
//	// Output: {"level":"error","time":"2024-03-07T10:00:00Z","message":"Failed to initialize database connection"}
//	// Then exits with status 1
func (z *zlogImpl) Fatal(message string) {
	z.Message(message)
	// Ensure logs are written before exit
	if handler, ok := z.logger.Handler().(interface{ Sync() error }); ok {
		_ = handler.Sync()
	}
	os.Stdout.Sync()
	os.Exit(1)
}

// Fatalf logs the formatted message at error level and then terminates the program with exit code 1.
// This is a terminal operation that should be used only when the application cannot continue running.
// After calling Fatalf, the program will exit immediately.
// The method ensures that the log message is written to the output before exiting.
// Note: Deferred functions will NOT be executed as os.Exit(1) is called directly.
//
// Example:
//
//	Error().Fatalf("Failed to initialize %s connection", "database")
//	// Output: {"level":"error","time":"2024-03-07T10:00:00Z","message":"Failed to initialize database connection"}
//	// Then exits with status 1
func (z *zlogImpl) Fatalf(format string, args ...any) {
	z.Messagef(format, args...)
	// Ensure logs are written before exit
	if handler, ok := z.logger.Handler().(interface{ Sync() error }); ok {
		_ = handler.Sync()
	}
	os.Stdout.Sync()
	os.Exit(1)
}

func (z *zlogImpl) appendAttr(attr slog.Attr) ZLogger {
	z.attrs = append(z.attrs, attr)
	return z
}

func (z *zlogImpl) appendAttrs(attrs ...any) ZLogger {
	z.attrs = append(z.attrs, attrs...)
	return z
}

// applyAutoFeatures applies automatic features based on global config
func (z *zlogImpl) applyAutoFeatures(level slog.Level) ZLogger {
	var autoSource, autoCallStack bool
	cfg := snapshotConfig()

	switch level {
	case slog.LevelDebug:
		autoSource = cfg.Debug.AutoSource
		autoCallStack = cfg.Debug.AutoCallStack
	case slog.LevelInfo:
		autoSource = cfg.Info.AutoSource
		autoCallStack = cfg.Info.AutoCallStack
	case slog.LevelWarn:
		autoSource = cfg.Warn.AutoSource
		autoCallStack = cfg.Warn.AutoCallStack
	case slog.LevelError:
		autoSource = cfg.Error.AutoSource
		autoCallStack = cfg.Error.AutoCallStack
	}

	if autoSource {
		if source, ok := getSourceString(3); ok {
			z.appendAttr(slog.String("source", source))
		}
	}

	if autoCallStack {
		callStack := make([]string, 0)
		for skip := 3; skip < z.maxCallStackDepth; skip++ {
			current, ok := getSourceString(skip)
			if !ok {
				continue
			}
			callStack = append(callStack, current)
			if strings.HasPrefix(current, "#main.main") {
				break
			}
		}
		z.appendAttr(slog.Any("callstack", callStack))
	}

	return z
}

// getMaxCallStackDepth returns the max call stack depth for the given level
// If config value is 0, returns the default value
func getMaxCallStackDepth(level slog.Level) int {
	cfg := snapshotConfig()
	switch level {
	case slog.LevelDebug:
		if cfg.Debug.MaxCallStackDepth > 0 {
			return cfg.Debug.MaxCallStackDepth
		}
		return defaultCallStackDepths[level]
	case slog.LevelInfo:
		if cfg.Info.MaxCallStackDepth > 0 {
			return cfg.Info.MaxCallStackDepth
		}
		return defaultCallStackDepths[level]
	case slog.LevelWarn:
		if cfg.Warn.MaxCallStackDepth > 0 {
			return cfg.Warn.MaxCallStackDepth
		}
		return defaultCallStackDepths[level]
	case slog.LevelError:
		if cfg.Error.MaxCallStackDepth > 0 {
			return cfg.Error.MaxCallStackDepth
		}
		return defaultCallStackDepths[level]
	default:
		return 5
	}
}

func getSourceString(skip int) (string, bool) {
	pc, file, line, ok := runtime.Caller(skip)
	if !ok {
		return "", false
	}

	var funcName string
	fn := runtime.FuncForPC(pc)
	if fn == nil {
		funcName = "?"
	} else {
		funcName = fn.Name()
		moduleSeparator := strings.LastIndex(funcName, "/")
		if moduleSeparator != -1 {
			funcName = funcName[moduleSeparator+1:]
		}
	}
	var b strings.Builder
	b.WriteByte('#')
	b.WriteString(funcName)
	b.WriteString(" @ ")
	b.WriteString(file)
	b.WriteByte(':')
	b.WriteString(strconv.FormatInt(int64(line), 10))
	return b.String(), true
}

func parseLogInfo(level string) (slog.Level, bool) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug, true
	case "info":
		return slog.LevelInfo, true
	case "warn":
		return slog.LevelWarn, true
	case "error":
		return slog.LevelError, true
	}
	return 0, false
}
