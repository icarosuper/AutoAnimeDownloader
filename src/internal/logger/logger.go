package logger

import (
	"AutoAnimeDownloader/src/internal/datadir"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	Logger      zerolog.Logger
	logFile     *lumberjack.Logger
	logFilePath string
)

func Init(development bool) {
	zerolog.CallerMarshalFunc = func(pc uintptr, file string, line int) string {
		return filepath.Base(file) + ":" + strconv.Itoa(line)
	}

	zerolog.TimeFieldFormat = time.RFC3339

	logDir, err := datadir.Path()
	if err != nil {
		logFilePath = ""
	} else {
		logFilePath = filepath.Join(logDir, "daemon.log")

		logFile = &lumberjack.Logger{
			Filename:   logFilePath,
			MaxSize:    10,
			MaxBackups: 5,
			MaxAge:     30,
			Compress:   true,
		}
	}

	// Setup console writer (for development) or stderr (for production)
	var consoleWriter io.Writer
	if development {
		consoleWriter = zerolog.ConsoleWriter{
			Out:        os.Stderr,
			TimeFormat: time.RFC3339,
			NoColor:    false,
		}
	} else {
		consoleWriter = os.Stderr
	}

	// File first (decisions/143): io.MultiWriter stops at the first writer that fails, and the
	// Windows daemon is a GUI binary whose stderr is invalid unless it was started from a terminal.
	var writers []io.Writer
	if logFile != nil {
		writers = append(writers, logFile)
	}
	writers = append(writers, consoleWriter)

	multiWriter := io.MultiWriter(writers...)

	level := zerolog.DebugLevel
	if !development {
		level = zerolog.InfoLevel
	}

	Logger = zerolog.New(multiWriter).
		With().
		Timestamp().
		Caller().
		Logger().
		Level(level)

	log.Logger = Logger
}

// InitDebug configures the logger for a one-shot debug run: console output
// stays pretty (same as Init(true)), but the structured JSONL trace goes to
// filePath instead of the production daemon.log. Returns a close func for
// the opened file — callers should defer it. Does not touch
// ~/.autoAnimeDownloader in any way.
func InitDebug(filePath string) (close func() error, err error) {
	zerolog.CallerMarshalFunc = func(pc uintptr, file string, line int) string {
		return filepath.Base(file) + ":" + strconv.Itoa(line)
	}
	zerolog.TimeFieldFormat = time.RFC3339

	f, err := os.Create(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to create debug log file: %w", err)
	}

	consoleWriter := zerolog.ConsoleWriter{
		Out:        os.Stderr,
		TimeFormat: time.RFC3339,
		NoColor:    false,
	}

	// File first, for the same reason as in Init.
	multiWriter := io.MultiWriter(f, consoleWriter)

	Logger = zerolog.New(multiWriter).
		With().
		Timestamp().
		Caller().
		Logger().
		Level(zerolog.DebugLevel)

	log.Logger = Logger

	return f.Close, nil
}

func SetLevel(level zerolog.Level) {
	zerolog.SetGlobalLevel(level)
	Logger = Logger.Level(level)
	log.Logger = Logger
}

func WithError(err error) *zerolog.Event {
	return Logger.Error().Err(err).Stack()
}

func Debug(msg string) {
	Logger.Debug().Msg(msg)
}

func Info(msg string) {
	Logger.Info().Msg(msg)
}

func Warn(msg string) {
	Logger.Warn().Msg(msg)
}

func Error(msg string) {
	Logger.Error().Msg(msg)
}

func ErrorWithStack(err error, msg string) {
	Logger.Error().Err(err).Stack().Msg(msg)
}

func GetLogFilePath() string {
	return logFilePath
}

// GetExpectedLogFilePath returns the expected log file path without initializing the logger
// This is useful for CLI tools that need to read logs without initializing the logger
func GetExpectedLogFilePath() (string, error) {
	logDir, err := datadir.Path()
	if err != nil {
		return "", err
	}
	return filepath.Join(logDir, "daemon.log"), nil
}

func Close() error {
	if logFile != nil {
		// lumberjack doesn't have a Close method, but we can set it to nil
		// The file will be closed when the program exits
		logFile = nil
	}
	return nil
}
