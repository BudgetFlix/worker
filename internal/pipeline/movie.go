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

		logger.Loging("The basic:")
		logger.Job(job)

		err := storage.MoveJob(
			job,
			cfg.ProcessDir,
		)

		if err != nil {
			return moveFailedJob(cfg, job, &job.Items[0], err)
		}

		logger.Loging("✅ Success moving to process dir")
		logger.Job(job)

		item := &job.Items[0]

		err = storage.ChangeState(
			item,
			storage.StateReady,
			storage.StateProcessing,
		)

		if err != nil {
			return moveFailedJob(cfg, job, item, err)
		}

		logger.Loging("✅ Success set state to .processing")
		logger.Job(job)

		job.Outdir, err = storage.CreateMovieLibraryDir(
			cfg,
			job,
		)

		if err != nil {
			return moveFailedJob(cfg, job, item, err)
		}

		logger.Loging("✅ Create the outdir")
		logger.Job(job)

		logger.Loging("Start the encode")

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
			return moveFailedJob(cfg, job, item, err)
		}

		_ = monitor.Stop(context.Background(), true)

		logger.Loging("✅ Success encode")
		logger.Job(job)

		err = storage.MovePoster(job, cfg.MovieSource)
		if err != nil {
			return moveFailedJob(cfg, job, item, err)
		}

		err = storage.MoveBackground(job, cfg.MovieSource)
		if err != nil {
			return moveFailedJob(cfg, job, item, err)
		}

		err = storage.ChangeState(
			item,
			storage.StateProcessing,
			storage.StateDone,
		)

		if err != nil {
			return moveFailedJob(cfg, job, item, err)
		}

		logger.Loging("✅ Success .done extension")
		logger.Job(job)

		err = storage.MoveJob(
			job,
			cfg.DoneDir,
		)

		if err != nil {
			return moveFailedJob(cfg, job, item, err)
		}

		logger.Loging("✅ Success moving to done dir")
		logger.Job(job)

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

	if len(errs) > 1 {
		return errors.Join(errs...)
	}

	return cause
}
