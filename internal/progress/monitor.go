package progress

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"

	"worker/internal/logger"
)

const defaultPollInterval = 500 * time.Millisecond

var (
	openingSegmentPattern = regexp.MustCompile(`Opening '(.+)' for writing`)
	segmentNamePattern    = regexp.MustCompile(`^seg_([0-9]+)\.ts$`)
)

type Publisher interface {
	PublishProgress(
		ctx context.Context,
		jobID string,
		completed int,
	) error
}

type Monitor struct {
	outputDir string
	jobID     string
	publisher Publisher
	interval  time.Duration

	mu            sync.Mutex
	activeIndex   int
	lastPublished int
	started       bool
	stopped       bool
	cancel        context.CancelFunc
	done          chan struct{}
}

func NewMonitor(
	outputDir string,
	jobID string,
	publisher Publisher,
) *Monitor {

	return &Monitor{
		outputDir:   outputDir,
		jobID:       jobID,
		publisher:   publisher,
		interval:    defaultPollInterval,
		activeIndex: -1,
	}
}

func (m *Monitor) Start(parent context.Context) {
	m.mu.Lock()
	if m.started || m.stopped {
		m.mu.Unlock()
		return
	}

	ctx, cancel := context.WithCancel(parent)
	m.started = true
	m.cancel = cancel
	m.done = make(chan struct{})
	done := m.done
	m.mu.Unlock()

	go m.run(ctx, done)
}

func (m *Monitor) ObserveStderrLine(line string) {
	matches := openingSegmentPattern.FindStringSubmatch(line)
	if len(matches) != 2 {
		return
	}

	index, ok := segmentIndex(filepath.Base(matches[1]))
	if !ok {
		return
	}

	m.mu.Lock()
	if index > m.activeIndex {
		m.activeIndex = index
	}
	m.mu.Unlock()
}

func (m *Monitor) Stop(
	ctx context.Context,
	flush bool,
) error {

	m.mu.Lock()
	m.stopped = true
	cancel := m.cancel
	done := m.done
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}

	if !flush {
		return nil
	}

	if err := m.publish(ctx, m.countAllSegments()); err != nil {
		logger.Error(m.jobID, "PROGRESS_FLUSH_FAILED", err)
		return err
	}

	return nil
}

func (m *Monitor) run(
	ctx context.Context,
	done chan struct{},
) {
	defer close(done)

	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = m.scanAndPublish(ctx)
		}
	}
}

func (m *Monitor) scanAndPublish(ctx context.Context) error {
	m.mu.Lock()
	activeIndex := m.activeIndex
	m.mu.Unlock()

	if activeIndex <= 0 {
		return nil
	}

	if err := m.publish(ctx, m.countCompletedSegments(activeIndex)); err != nil {
		logger.Error(m.jobID, "PROGRESS_PUBLISH_FAILED", err)
		return err
	}

	return nil
}

func (m *Monitor) publish(
	ctx context.Context,
	count int,
) error {
	if count <= 0 {
		return nil
	}

	m.mu.Lock()
	if count <= m.lastPublished {
		m.mu.Unlock()
		return nil
	}
	m.lastPublished = count
	m.mu.Unlock()

	logger.Stage(m.jobID, "ENCODE_PROGRESS", "completed_segments=%d", count)

	if m.publisher == nil {
		return nil
	}

	if err := m.publisher.PublishProgress(ctx, m.jobID, count); err != nil {
		return err
	}

	return nil
}

func (m *Monitor) countCompletedSegments(activeIndex int) int {
	entries, err := os.ReadDir(m.outputDir)
	if err != nil {
		return 0
	}

	present := make(map[int]struct{}, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		index, ok := segmentIndex(entry.Name())
		if !ok {
			continue
		}
		present[index] = struct{}{}
	}

	count := 0
	for i := 0; i < activeIndex; i++ {
		if _, ok := present[i]; !ok {
			break
		}
		count++
	}

	return count
}

func (m *Monitor) countAllSegments() int {
	entries, err := os.ReadDir(m.outputDir)
	if err != nil {
		return 0
	}

	present := make(map[int]struct{}, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		index, ok := segmentIndex(entry.Name())
		if !ok {
			continue
		}
		present[index] = struct{}{}
	}

	count := 0
	for {
		if _, ok := present[count]; !ok {
			break
		}
		count++
	}

	return count
}

func segmentIndex(name string) (int, bool) {
	matches := segmentNamePattern.FindStringSubmatch(name)
	if len(matches) != 2 {
		return 0, false
	}

	index, err := strconv.Atoi(matches[1])
	if err != nil {
		return 0, false
	}

	return index, true
}
