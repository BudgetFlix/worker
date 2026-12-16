package pipeline

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"worker/internal/config"
	"worker/internal/ffmpeg"
	"worker/internal/job"
	"worker/internal/logger"
	"worker/internal/progress"
	"worker/internal/storage"
)

type ProgressPublisher interface {
	PublishProgress(
		ctx context.Context,
		jobID string,
		completed int,
	) error
}

type Movie struct {
	wg                *sync.WaitGroup
	progressPublisher ProgressPublisher
}

func NewMovie(
	wg *sync.WaitGroup,
	progressPublisher ProgressPublisher,
) *Movie {

	return &Movie{
		wg:                wg,
		progressPublisher: progressPublisher,
	}
}

func (p *Movie) Execute(
	ctx context.Context,
	job *job.MediaJob,
) error {

	if len(job.Items) != 1 {
		return errors.New(
			"movie pipeline requires exactly one video item",
		)
	}

	return p.protected(func() error {

		cfg := config.Load()

		err := storage.MoveJob(
			job,
			cfg.ProcessDir,
		)

		if err != nil {
			return moveFailedJob(cfg, job, &job.Items[0], "MOVE_TO_PROCESS", err)
		}

		logger.Stage(job.ID, "MOVED_TO_PROCESS", "path=%q", job.Path)

		item := &job.Items[0]

		err = storage.ChangeState(
			item,
			storage.StateReady,
			storage.StateProcessing,
		)

		if err != nil {
			return moveFailedJob(cfg, job, item, "MARK_PROCESSING", err)
		}

		logger.Stage(job.ID, "PROCESSING", "file=%q", item.Path)

		job.Outdir, err = storage.CreateMovieLibraryDir(
			cfg,
			job,
		)

		if err != nil {
			return moveFailedJob(cfg, job, item, "CREATE_OUTPUT_DIR", err)
		}

		logger.Stage(job.ID, "OUTPUT_READY", "dir=%q", job.Outdir)

		logger.Stage(
			job.ID,
			"ENCODE_START",
			"input=%q output=%q",
			item.Path,
			job.Outdir,
		)

		monitor := progress.NewMonitor(
			job.Outdir,
			job.ID,
			p.progressPublisher,
		)
		monitor.Start(context.Background())
		defer monitor.Stop(context.Background(), false)

		err = ffmpeg.HLSWithObserver(
			context.Background(),
			item.Path,
			job.Outdir,
			monitor.ObserveStderrLine,
		)

		if err != nil {
			_ = monitor.Stop(context.Background(), false)
			return moveFailedJob(cfg, job, item, "ENCODE", err)
		}

		_ = monitor.Stop(context.Background(), true)

		logger.Stage(job.ID, "ENCODE_DONE", "")

		err = storage.MovePoster(job, cfg.MovieSource)
		if err != nil {
			return moveFailedJob(cfg, job, item, "MOVE_POSTER", err)
		}

		logger.Stage(job.ID, "POSTER_MOVED", "")

		err = storage.MoveBackground(job, cfg.MovieSource)
		if err != nil {
			return moveFailedJob(cfg, job, item, "MOVE_BACKGROUND", err)
		}

		logger.Stage(job.ID, "BACKGROUND_MOVED", "")

		err = storage.ChangeState(
			item,
			storage.StateProcessing,
			storage.StateDone,
		)

		if err != nil {
			return moveFailedJob(cfg, job, item, "MARK_DONE", err)
		}

		logger.Stage(job.ID, "DONE_STATE", "")

		err = storage.MoveJob(
			job,
			cfg.DoneDir,
		)

		if err != nil {
			return moveFailedJob(cfg, job, item, "MOVE_TO_DONE", err)
		}

		logger.Stage(job.ID, "DONE", "path=%q", job.Path)

		return nil
	})
}

func (p *Movie) protected(
	fn func() error,
) error {

	p.wg.Add(1)
	defer p.wg.Done()

	return fn()
}

func moveFailedJob(
	cfg config.Config,
	job *job.MediaJob,
	item *job.VideoItem,
	stage string,
	cause error,
) error {

	var stateErr error

	if item != nil {
		stateErr = storage.ChangeToError(item)
	}

	moveErr := storage.MoveJob(
		job,
		cfg.ErrorDir,
	)

	errs := []error{cause}

	if stateErr != nil {
		errs = append(
			errs,
			fmt.Errorf(
				"mark failed job: %w",
				stateErr,
			),
		)
	}

	if moveErr != nil {
		errs = append(
			errs,
			fmt.Errorf(
				"move failed job to error directory: %w",
				moveErr,
			),
		)
	}

	result := cause
	if len(errs) > 1 {
		result = errors.Join(errs...)
	}

	logger.Failure(job.ID, stage, result)

	return result
}
