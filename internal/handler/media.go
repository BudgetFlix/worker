package handler

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"

	"worker/internal/config"
	"worker/internal/job"
	"worker/internal/logger"
	"worker/internal/pipeline"
	"worker/internal/storage"
)

var PipelineWG sync.WaitGroup

func Media(msg amqp.Delivery) error {
	return MediaWithProgress(msg, nil)
}

func MediaHandler(
	progressPublisher pipeline.ProgressPublisher,
) func(amqp.Delivery) error {

	return func(msg amqp.Delivery) error {
		return MediaWithProgress(msg, progressPublisher)
	}
}

func MediaWithProgress(
	msg amqp.Delivery,
	progressPublisher pipeline.ProgressPublisher,
) error {

	mediajob, err := job.FromJSON(msg.Body)
	if err != nil {
		logger.Error("", "PARSE_FAILED", err)
		return err
	}

	logger.Stage(
		mediajob.ID,
		"RECEIVED",
		"type=%s media=%d items=%d",
		mediajob.Type,
		mediajob.MediaID,
		len(mediajob.Items),
	)

	cfg := config.Load()
	if filepath.Clean(filepath.Dir(mediajob.Path)) == filepath.Clean(cfg.DoneDir) {
		logger.Stage(mediajob.ID, "SKIPPED", "reason=already_done")
		return nil
	}

	err = job.Validate(mediajob)
	if err != nil {
		return failMediaJob(mediajob, "VALIDATE", err)
	}

	logger.Stage(mediajob.ID, "VALIDATED", "")

	switch mediajob.Type {
	case job.MediaTypeMovie:
		if len(mediajob.Items) != 1 {
			return failMediaJob(
				mediajob,
				"VALIDATE_ITEMS",
				errors.New("movie pipeline requires exactly one video item"),
			)
		}
	default:
		return failMediaJob(
			mediajob,
			"VALIDATE_TYPE",
			fmt.Errorf("unsuported media type %s", mediajob.Type),
		)
	}

	for i := range mediajob.Items {
		item := &mediajob.Items[i]
		fromState := storage.StateNew
		if strings.HasSuffix(item.Path, string(storage.StateError)) {
			fromState = storage.StateError
		}

		err = storage.ChangeState(item, fromState, storage.StateReady)
		if err != nil {
			return failMediaJob(mediajob, "MARK_READY", err)
		}
	}

	logger.Stage(mediajob.ID, "READY", "")

	switch mediajob.Type {

	case job.MediaTypeMovie:
		pipe := pipeline.NewMovie(&PipelineWG, progressPublisher)

		return pipe.Execute(
			context.Background(),
			mediajob,
		)

	default:
		return fmt.Errorf("unsuported media type %s", mediajob.Type)
	}

}

func failMediaJob(
	mediajob *job.MediaJob,
	stage string,
	cause error,
) error {
	cfg := config.Load()
	errs := []error{cause}

	for i := range mediajob.Items {
		if err := storage.ChangeToError(&mediajob.Items[i]); err != nil {
			errs = append(errs, fmt.Errorf("mark failed item: %w", err))
		}
	}

	if filepath.Clean(filepath.Dir(mediajob.Path)) != filepath.Clean(cfg.ErrorDir) {
		if err := storage.MoveJob(mediajob, cfg.ErrorDir); err != nil {
			errs = append(errs, fmt.Errorf("move failed job to error directory: %w", err))
		}
	}

	result := errors.Join(errs...)
	logger.Failure(mediajob.ID, stage, result)

	return result
}
