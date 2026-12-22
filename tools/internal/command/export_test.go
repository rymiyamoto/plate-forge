package command

import (
	"io"
	"time"
)

func NewWithWaitDelay(environ []string, stdout, stderr io.Writer, delay time.Duration) Func {
	return newFunc(environ, stdout, stderr, delay)
}
