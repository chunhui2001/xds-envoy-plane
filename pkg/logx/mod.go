package logx

import (
	"log"
	"xds-envoy-plane/pkg/conf"
)

var Log Logger

func Init(conf *conf.LoggerConf) {
	Log = NewLogger(conf)
}

func Println(msg any) {
	log.Println(msg)
}

func Printf(format string, args ...any) {
	log.Printf(format, args...)
}

func Info(msg string) {
	Log.Infoe1().Msg(msg)
}

func Infof(format string, args ...any) {
	Log.Infoe1().Msgf(format, args...)
}

func Warnf(format string, args ...any) {
	Log.Warne1().Msgf(format, args...)
}

func Error(msg string) {
	Log.Errore1().Msg(msg)
}

func Errorf(format string, args ...any) {
	Log.Errore1().Msgf(format, args...)
}

func Debug(msg string) {
	Log.Debuge1().Msg(msg)
}

func Debugf(format string, args ...any) {
	Log.Debuge1().Msgf(format, args...)
}

func Fatalf(format string, args ...any) {
	Log.Fatale1().Msgf(format, args...)
}

func Fatal(format string) {
	Log.Fatale1().Msg(format)
}
