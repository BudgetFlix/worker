package logger

import (
	"errors"
	"log"
	"strings"
	"testing"
)

func captureLog(t *testing.T) *strings.Builder {
	t.Helper()

	var output strings.Builder
	oldWriter := log.Writer()
	oldFlags := log.Flags()
	oldPrefix := log.Prefix()

	log.SetOutput(&output)
	log.SetFlags(0)
	log.SetPrefix("")

	t.Cleanup(func() {
		Configure(false)
		log.SetOutput(oldWriter)
		log.SetFlags(oldFlags)
		log.SetPrefix(oldPrefix)
	})

	return &output
}

func TestDisabledLoggerWritesNothing(t *testing.T) {
	output := captureLog(t)
	Configure(false)

	Stage("job-1", "RECEIVED", "type=%s", "MOVIE")
	Error("job-1", "ACK_FAILED", errors.New("boom"))
	Failure("job-1", "ENCODE", errors.New("failed"))

	if output.Len() != 0 {
		t.Fatalf("expected no output while disabled, got %q", output.String())
	}
}

func TestEnabledLoggerWritesStageLine(t *testing.T) {
	output := captureLog(t)
	Configure(true)

	Stage("job-1", "RECEIVED", "type=%s items=%d", "MOVIE", 2)

	want := "[RECEIVED] job=job-1 type=MOVIE items=2\n"
	if output.String() != want {
		t.Fatalf("expected %q, got %q", want, output.String())
	}
}

func TestEnabledLoggerWritesGlobalStageLine(t *testing.T) {
	output := captureLog(t)
	Configure(true)

	Stage("", "CONSUMER_START", "queue=%s", "video.upload")

	want := "[CONSUMER_START] queue=video.upload\n"
	if output.String() != want {
		t.Fatalf("expected %q, got %q", want, output.String())
	}
}

func TestEnabledLoggerWritesErrorLine(t *testing.T) {
	output := captureLog(t)
	Configure(true)

	Error("job-1", "ACK_FAILED", errors.New("boom\nline2"))

	want := "[ACK_FAILED] job=job-1 error=\"boom\\nline2\"\n"
	if output.String() != want {
		t.Fatalf("expected %q, got %q", want, output.String())
	}
}

func TestEnabledLoggerWritesFailureLine(t *testing.T) {
	output := captureLog(t)
	Configure(true)

	Failure("job-1", "ENCODE", errors.New("ffmpeg failed"))

	want := "[FAILED] job=job-1 stage=ENCODE error=\"ffmpeg failed\"\n"
	if output.String() != want {
		t.Fatalf("expected %q, got %q", want, output.String())
	}
}
