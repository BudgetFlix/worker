package logger

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync/atomic"
)

var enabled atomic.Bool

func Configure(on bool) {
	enabled.Store(on)
}

func Enabled() bool {
	return enabled.Load()
}

func Stage(
	jobID string,
	stage string,
	format string,
	args ...any,
) {
	if !enabled.Load() {
		return
	}

	line := formatPrefix(jobID, stage)
	if format != "" {
		line += " "
		if len(args) > 0 {
			line += fmt.Sprintf(format, args...)
		} else {
			line += format
		}
	}

	log.Print(line)
}

func Error(
	jobID string,
	stage string,
	err error,
) {
	if !enabled.Load() {
		return
	}

	line := formatPrefix(jobID, stage)
	if err != nil {
		line += " error=" + strconv.Quote(err.Error())
	}

	log.Print(line)
}

func Failure(
	jobID string,
	stage string,
	err error,
) {
	if !enabled.Load() {
		return
	}

	line := "[FAILED]"
	if jobID != "" {
		line += " job=" + jobID
	}
	if stage != "" {
		line += " stage=" + stage
	}
	if err != nil {
		line += " error=" + strconv.Quote(err.Error())
	}

	log.Print(line)
}

func formatPrefix(
	jobID string,
	stage string,
) string {
	var builder strings.Builder
	builder.WriteByte('[')
	builder.WriteString(stage)
	builder.WriteByte(']')

	if jobID != "" {
		builder.WriteString(" job=")
		builder.WriteString(jobID)
	}

	return builder.String()
}
