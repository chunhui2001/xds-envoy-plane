package logx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"gopkg.in/natefinch/lumberjack.v2"

	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/stdout"
	"xds-envoy-plane/pkg/utils"
)

var SkipFieldsForConsole = []string{"@timestamp", "@version", "app", "build_git_hash", "build_git_version", "build_name", "build_timestamp", "captain_gen", "captain_seq", "env", "hostname", "logger_name", "thread_name"}

type Logger struct {
	zerolog.Logger
}

func newConsoleWriter(out io.Writer) zerolog.ConsoleWriter {
	w := zerolog.ConsoleWriter{
		Out:        out,
		NoColor:    true,
		TimeFormat: stdout.TimeStampFormat,
	}

	w.FieldsExclude = SkipFieldsForConsole

	w.FormatTimestamp = func(i any) string {
		return time.Now().Format(stdout.TimeStampFormat) // 自动包含时区
	}

	w.FormatLevel = func(i any) string {
		return strings.ToUpper(fmt.Sprintf("%s", i))
	}

	return w
}

func NewLogger(conf *conf.LoggerConf) Logger {
	var writers = []io.Writer{
		newConsoleWriter(os.Stdout),
	}

	if strings.Contains(conf.LogOutput, "file") {
		switch conf.LogFileFormat {
		case "txt":
			writers = append(writers, newConsoleWriter(getFileRotate(conf)))
		case "json":
			writers = append(writers, io.Writer(getFileRotate(conf)))
		default:
			// disable file write
		}
	}

	mw := zerolog.MultiLevelWriter(
		writers...,
	)

	logLevel, err := zerolog.ParseLevel(conf.LogLevel)

	if err != nil {
		logLevel = zerolog.DebugLevel
	}

	l := zerolog.New(mw).
		Level(logLevel).
		With().
		// 修复封装log后 “导致 caller 跳帧” 问题
		//Caller().
		// CallerWithSkipFrameCount(zeroglog.CallerSkipFrameCount+1).
		Str("app", os.Getenv("APP_NAME")).
		Str("build_git_hash", os.Getenv("BUILD_GIT_VERSION")).
		Str("captain_gen", os.Getenv("CAPTAIN_GEN")).
		Str("env", os.Getenv("ENV")).
		Logger()

	logger := Logger{
		Logger: l,
	}

	return logger
}

func getFileRotate(conf *conf.LoggerConf) *lumberjack.Logger {
	return &lumberjack.Logger{
		Compress:   true, // gzip 压缩旧文件
		Filename:   filepath.Join(conf.LogDir, utils.Default(conf.LogFileName, "default.log")),
		MaxSize:    conf.LogFileMaxSize,    // MB，超过后切分
		MaxBackups: conf.LogFileMaxBackups, // 最多保留 10 个旧文件
		MaxAge:     conf.LogFileMaxAge,     // 保留 30 天
	}
}

func (l Logger) WithThreadName0() Logger {
	return Logger{
		Logger: l.Logger.With().
			Str("thread_name", fmt.Sprintf("thread-g%d-t%d", GoroutineID(), ThreadID())).
			Str("@timestamp", time.Now().Format(stdout.TimeStampFormat)).
			Caller().
			Logger(),
	}
}

func (l Logger) WithThreadName1() Logger {
	return Logger{
		Logger: l.Logger.With().
			CallerWithSkipFrameCount(zerolog.CallerSkipFrameCount+1).
			Str("thread_name", fmt.Sprintf("thread-g%d-t%d", GoroutineID(), ThreadID())).
			Str("@timestamp", time.Now().Format(stdout.TimeStampFormat)).
			Logger(),
	}
}

func (l Logger) WithThreadName3() Logger {
	return Logger{
		Logger: l.Logger.With().
			CallerWithSkipFrameCount(zerolog.CallerSkipFrameCount+3).
			Str("thread_name", fmt.Sprintf("thread-g%d-t%d", GoroutineID(), ThreadID())).
			Str("@timestamp", time.Now().Format(stdout.TimeStampFormat)).
			Logger(),
	}
}

func (l Logger) infol() *zerolog.Event {
	return l.Logger.Info()
}

func (l Logger) Infoe() *zerolog.Event {
	return l.WithThreadName0().infol()
}

func (l Logger) Infoe1() *zerolog.Event {
	return l.WithThreadName1().infol()
}

func (l Logger) Infoe3() *zerolog.Event {
	return l.WithThreadName3().infol()
}

func (l Logger) Infof(format string, args ...any) {
	l.Infoe1().Msgf(format, args...)
}

func (l Logger) Info(msg string) {
	l.Infoe1().Msg(msg)
}

func (l Logger) warnl() *zerolog.Event {
	return l.Logger.Warn()
}

func (l Logger) Warne() *zerolog.Event {
	return l.WithThreadName0().warnl()
}

func (l Logger) Warne1() *zerolog.Event {
	return l.WithThreadName1().warnl()
}

func (l Logger) Warne3() *zerolog.Event {
	return l.WithThreadName3().warnl()
}

func (l Logger) Warnf(format string, args ...any) {
	l.Warne1().Msgf(format, args...)
}

func (l Logger) Warn(msg string) {
	l.Warne1().Msg(msg)
}

func (l Logger) errorl() *zerolog.Event {
	return l.Logger.Error()
}

func (l Logger) Errore() *zerolog.Event {
	return l.WithThreadName0().errorl()
}

func (l Logger) Errore1() *zerolog.Event {
	return l.WithThreadName1().errorl()
}

func (l Logger) Errore3() *zerolog.Event {
	return l.WithThreadName3().errorl()
}

func (l Logger) Errorf(format string, args ...any) {
	l.Errore1().Msgf(format, args...)
}

func (l Logger) Error(msg string) {
	l.Errore1().Msg(msg)
}

func (l Logger) debugl() *zerolog.Event {
	return l.Logger.Debug()
}

func (l Logger) Debuge() *zerolog.Event {
	return l.WithThreadName0().debugl()
}

func (l Logger) Debuge1() *zerolog.Event {
	return l.WithThreadName1().debugl()
}

func (l Logger) Debuge3() *zerolog.Event {
	return l.WithThreadName3().debugl()
}

func (l Logger) Debugf(format string, args ...any) {
	l.Debuge1().Msgf(format, args...)
}

func (l Logger) Debug(msg string) {
	l.Debuge1().Msg(msg)
}

func (l Logger) fatall() *zerolog.Event {
	return l.Logger.Fatal()
}

func (l Logger) Fatale() *zerolog.Event {
	return l.WithThreadName0().fatall()
}

func (l Logger) Fatale1() *zerolog.Event {
	return l.WithThreadName1().fatall()
}

func (l Logger) Fatale3() *zerolog.Event {
	return l.WithThreadName3().fatall()
}

func (l Logger) Fatalf(format string, args ...any) {
	l.Fatale1().Msgf(format, args...)
}

func (l Logger) Fatal(format string) {
	l.Fatale1().Msg(format)
}
