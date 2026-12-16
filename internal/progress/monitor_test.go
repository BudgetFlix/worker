package progress

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"worker/internal/logger"
)

type recordingPublisher struct {
	mu     sync.Mutex
	jobIDs []string
	counts []int
	err    error
}

func (p *recordingPublisher) PublishProgress(
	ctx context.Context,
	jobID string,
	completed int,
) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.jobIDs = append(p.jobIDs, jobID)
	p.counts = append(p.counts, completed)
	return p.err
}

func (p *recordingPublisher) published() ([]string, []int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return append([]string(nil), p.jobIDs...), append([]int(nil), p.counts...)
}

func (p *recordingPublisher) waitForPublish(t *testing.T, timeout time.Duration) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_, counts := p.published()
		if len(counts) > 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}

	t.Fatalf("timed out waiting for progress publish")
}

func writeFile(t *testing.T, path string) {
	t.Helper()

	if err := os.WriteFile(path, []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestMonitorCountsOnlyCompletedSegments(t *testing.T) {
	outputDir := t.TempDir()
	publisher := &recordingPublisher{}
	monitor := NewMonitor(outputDir, "job-1", publisher)

	writeFile(t, filepath.Join(outputDir, "seg_000.ts"))
	writeFile(t, filepath.Join(outputDir, "seg_001.ts.tmp"))
	writeFile(t, filepath.Join(outputDir, "notes.txt"))

	monitor.ObserveStderrLine("[hls @ 0x1] Opening '/movies/1/hls/seg_000.ts' for writing")
	monitor.scanAndPublish(context.Background())

	jobIDs, counts := publisher.published()
	if len(counts) != 0 {
		t.Fatalf("expected no progress while first segment is active, got jobs=%v counts=%v", jobIDs, counts)
	}

	writeFile(t, filepath.Join(outputDir, "seg_001.ts"))
	monitor.ObserveStderrLine("[hls @ 0x1] Opening '/movies/1/hls/seg_001.ts' for writing")
	monitor.scanAndPublish(context.Background())

	jobIDs, counts = publisher.published()
	if len(counts) != 1 || counts[0] != 1 || jobIDs[0] != "job-1" {
		t.Fatalf("expected one completed segment for job-1, got jobs=%v counts=%v", jobIDs, counts)
	}

	writeFile(t, filepath.Join(outputDir, "seg_002.ts"))
	writeFile(t, filepath.Join(outputDir, "seg_003.ts"))
	monitor.ObserveStderrLine("[hls @ 0x1] Opening '/movies/1/hls/seg_003.ts' for writing")
	monitor.scanAndPublish(context.Background())
	monitor.scanAndPublish(context.Background())

	_, counts = publisher.published()
	if len(counts) != 2 || counts[1] != 3 {
		t.Fatalf("expected multiple newly completed segments to publish once, got counts=%v", counts)
	}
}

func TestMonitorFlushesFinalSegmentOnStop(t *testing.T) {
	outputDir := t.TempDir()
	publisher := &recordingPublisher{}
	monitor := NewMonitor(outputDir, "job-2", publisher)
	monitor.interval = time.Hour

	writeFile(t, filepath.Join(outputDir, "seg_000.ts"))
	writeFile(t, filepath.Join(outputDir, "seg_001.ts"))
	writeFile(t, filepath.Join(outputDir, "seg_002.ts"))
	writeFile(t, filepath.Join(outputDir, "seg_003.ts.tmp"))
	monitor.ObserveStderrLine("[hls @ 0x1] Opening '/movies/2/hls/seg_002.ts' for writing")

	monitor.Start(context.Background())
	if err := monitor.Stop(context.Background(), true); err != nil {
		t.Fatal(err)
	}

	jobIDs, counts := publisher.published()
	if len(counts) != 1 || counts[0] != 3 || jobIDs[0] != "job-2" {
		t.Fatalf("expected final flush of 3 segments for job-2, got jobs=%v counts=%v", jobIDs, counts)
	}
}

func TestMonitorDoesNotFlushOnFailureStop(t *testing.T) {
	outputDir := t.TempDir()
	publisher := &recordingPublisher{}
	monitor := NewMonitor(outputDir, "job-3", publisher)
	monitor.interval = time.Hour

	writeFile(t, filepath.Join(outputDir, "seg_000.ts"))
	monitor.ObserveStderrLine("[hls @ 0x1] Opening '/movies/3/hls/seg_001.ts' for writing")

	monitor.Start(context.Background())
	if err := monitor.Stop(context.Background(), false); err != nil {
		t.Fatal(err)
	}

	_, counts := publisher.published()
	if len(counts) != 0 {
		t.Fatalf("expected no final flush on failed processing, got counts=%v", counts)
	}
}

func TestMonitorContinuesAfterPublishFailure(t *testing.T) {
	outputDir := t.TempDir()
	publisher := &recordingPublisher{err: errors.New("broker unavailable")}
	monitor := NewMonitor(outputDir, "job-4", publisher)

	writeFile(t, filepath.Join(outputDir, "seg_000.ts"))
	writeFile(t, filepath.Join(outputDir, "seg_001.ts"))
	monitor.ObserveStderrLine("[hls @ 0x1] Opening '/movies/4/hls/seg_002.ts' for writing")

	if err := monitor.scanAndPublish(context.Background()); err == nil {
		t.Fatal("expected publish error")
	}
	monitor.scanAndPublish(context.Background())
	monitor.scanAndPublish(context.Background())

	writeFile(t, filepath.Join(outputDir, "seg_002.ts"))
	monitor.ObserveStderrLine("[hls @ 0x1] Opening '/movies/4/hls/seg_003.ts' for writing")
	if err := monitor.scanAndPublish(context.Background()); err == nil {
		t.Fatal("expected publish error")
	}

	_, counts := publisher.published()
	if len(counts) != 2 || counts[0] != 2 || counts[1] != 3 {
		t.Fatalf("expected one publish attempt per changed count despite errors, got counts=%v", counts)
	}
}

func TestMonitorPollsAndStops(t *testing.T) {
	outputDir := t.TempDir()
	publisher := &recordingPublisher{}
	monitor := NewMonitor(outputDir, "job-5", publisher)
	monitor.interval = 5 * time.Millisecond

	writeFile(t, filepath.Join(outputDir, "seg_000.ts"))
	writeFile(t, filepath.Join(outputDir, "seg_001.ts"))
	monitor.ObserveStderrLine("[hls @ 0x1] Opening '/movies/5/hls/seg_002.ts' for writing")
	monitor.Start(context.Background())

	publisher.waitForPublish(t, time.Second)

	if err := monitor.Stop(context.Background(), false); err != nil {
		t.Fatal(err)
	}

	select {
	case <-monitor.done:
	default:
		t.Fatal("expected monitor goroutine to stop")
	}
}

func TestConcurrentMonitorsPublishIndependentJobs(t *testing.T) {
	publisher := &recordingPublisher{}

	firstDir := t.TempDir()
	secondDir := t.TempDir()
	first := NewMonitor(firstDir, "job-a", publisher)
	second := NewMonitor(secondDir, "job-b", publisher)
	first.interval = time.Hour
	second.interval = time.Hour

	writeFile(t, filepath.Join(firstDir, "seg_000.ts"))
	writeFile(t, filepath.Join(secondDir, "seg_000.ts"))
	writeFile(t, filepath.Join(secondDir, "seg_001.ts"))
	first.ObserveStderrLine("[hls @ 0x1] Opening '/movies/a/hls/seg_001.ts' for writing")
	second.ObserveStderrLine("[hls @ 0x1] Opening '/movies/b/hls/seg_002.ts' for writing")

	first.Start(context.Background())
	second.Start(context.Background())

	if err := first.Stop(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if err := second.Stop(context.Background(), true); err != nil {
		t.Fatal(err)
	}

	jobIDs, counts := publisher.published()
	if len(counts) != 2 {
		t.Fatalf("expected two jobs to publish, got jobs=%v counts=%v", jobIDs, counts)
	}

	got := map[string]int{}
	for i := range jobIDs {
		got[jobIDs[i]] = counts[i]
	}
	if got["job-a"] != 1 || got["job-b"] != 2 {
		t.Fatalf("expected independent counts job-a=1 job-b=2, got %v", got)
	}
}

func TestMonitorLogsProgressOnlyOnCountChanges(t *testing.T) {
	outputDir := t.TempDir()
	publisher := &recordingPublisher{}
	monitor := NewMonitor(outputDir, "job-log", publisher)
	monitor.interval = time.Hour

	var output strings.Builder
	oldWriter := log.Writer()
	oldFlags := log.Flags()
	oldPrefix := log.Prefix()
	log.SetOutput(&output)
	log.SetFlags(0)
	log.SetPrefix("")
	logger.Configure(true)
	t.Cleanup(func() {
		logger.Configure(false)
		log.SetOutput(oldWriter)
		log.SetFlags(oldFlags)
		log.SetPrefix(oldPrefix)
	})

	writeFile(t, filepath.Join(outputDir, "seg_000.ts"))
	writeFile(t, filepath.Join(outputDir, "seg_001.ts"))
	monitor.ObserveStderrLine("[hls @ 0x1] Opening '/movies/log/hls/seg_002.ts' for writing")
	monitor.scanAndPublish(context.Background())
	monitor.scanAndPublish(context.Background())

	writeFile(t, filepath.Join(outputDir, "seg_002.ts"))
	if err := monitor.Stop(context.Background(), true); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected two progress log lines, got %q", output.String())
	}

	wantFirst := "[ENCODE_PROGRESS] job=job-log completed_segments=2"
	wantFinal := "[ENCODE_PROGRESS] job=job-log completed_segments=3"
	if lines[0] != wantFirst || lines[1] != wantFinal {
		t.Fatalf("expected %q and %q, got %q", wantFirst, wantFinal, lines)
	}
}
