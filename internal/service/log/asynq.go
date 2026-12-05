package log

import (
	"fmt"
	"log/slog"
	"os"
)

// Asynq adapts slog.Logger to the asynq.Logger interface.
type Asynq struct {
	l *slog.Logger
}

func CreateAsynq(l *slog.Logger) *Asynq {
	return &Asynq{l: l}
}

func (a *Asynq) Debug(args ...any) { a.l.Debug(fmt.Sprint(args...)) }
func (a *Asynq) Info(args ...any)  { a.l.Info(fmt.Sprint(args...)) }
func (a *Asynq) Warn(args ...any)  { a.l.Warn(fmt.Sprint(args...)) }
func (a *Asynq) Error(args ...any) { a.l.Error(fmt.Sprint(args...)) }
func (a *Asynq) Fatal(args ...any) {
	a.l.Error(fmt.Sprint(args...))
	os.Exit(1)
}
