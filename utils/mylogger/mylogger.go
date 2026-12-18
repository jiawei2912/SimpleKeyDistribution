package mylogger

import (
	"log"
	"os"
	"sync"
)

var mu sync.Mutex
var globalLogger *MyLogger

type MyLogger struct {
	lgr *log.Logger
}

func GetLogger() *MyLogger {
	mu.Lock()
	defer mu.Unlock()

	if globalLogger == nil {
		globalLogger = &MyLogger{lgr: log.New(os.Stderr, "", log.LstdFlags)}
	}

	return globalLogger
}

func (l *MyLogger) Info(fString string, args ...any) {
	l.lgr.Printf("[INFO] "+fString, args...)
}

func (l *MyLogger) Warning(fString string, args ...any) {
	l.lgr.Printf("[WARNING] "+fString, args...)
}

func (l *MyLogger) Error(fString string, args ...any) {
	l.lgr.Printf("[ERROR] "+fString, args...)
}

func (l *MyLogger) Fatal(fString string, args ...any) {
	l.lgr.Fatalf("[FATAL] "+fString, args...)
}
