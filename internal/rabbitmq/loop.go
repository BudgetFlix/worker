package rabbitmq

import (
	"context"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"worker/internal/config"
	"worker/internal/dto"
	"worker/internal/job"
	"worker/internal/logger"
)

func Loop(
	ctx context.Context,
	msgs <-chan amqp.Delivery,
	handler func(amqp.Delivery) error,
	producer *Producer,
	cfg *config.Config,
) {

	logger.Stage("", "CONSUMER_START", "queue=%s", cfg.UploadQueue)

	for {
		select {

		case <-ctx.Done():
			logger.Stage("", "CONSUMER_STOP", "")
			return

		case msg, ok := <-msgs:

			if !ok {
				logger.Stage("", "CHANNEL_CLOSED", "")
				return
			}

			err := handler(msg)

			if err != nil {
				handleError(ctx, msg, err, producer, cfg)
				continue
			}
			handleDone(ctx, msg, producer, cfg)
		}
	}
}

func handleDone(
	ctx context.Context,
	msg amqp.Delivery,
	producer *Producer,
	cfg *config.Config,
) {

	mediaJob, err := job.FromJSON(msg.Body)
	if err != nil {
		logger.Error("", "STATUS_PARSE_FAILED", err)
		if nackErr := Nack(msg); nackErr != nil {
			logger.Error("", "NACK_FAILED", nackErr)
		}
		return
	}

	retryMsg := dto.MediaRetryMsg{
		ID:     mediaJob.ID,
		Status: "DONE",
	}

	err = publishStatus(
		ctx,
		producer,
		cfg,
		cfg.UploadRetryQueue,
		retryMsg,
	)

	if err != nil {
		logger.Error(mediaJob.ID, "STATUS_PUBLISH_FAILED", err)
		if nackErr := NackRequeue(msg); nackErr != nil {
			logger.Error(mediaJob.ID, "NACK_REQUEUE_FAILED", nackErr)
		}
		return
	}

	logger.Stage(mediaJob.ID, "STATUS_SENT", "status=DONE")

	if err := Ack(msg); err != nil {
		logger.Error(mediaJob.ID, "ACK_FAILED", err)
		if nackErr := NackRequeue(msg); nackErr != nil {
			logger.Error(mediaJob.ID, "NACK_REQUEUE_FAILED", nackErr)
		}
		return
	}

	logger.Stage(mediaJob.ID, "ACKED", "")
}

func handleError(
	ctx context.Context,
	msg amqp.Delivery,
	processErr error,
	producer *Producer,
	cfg *config.Config,
) {

	mediaJob, err := job.FromJSON(msg.Body)
	if err != nil {
		if nackErr := Nack(msg); nackErr != nil {
			logger.Error("", "NACK_FAILED", nackErr)
		}
		return
	}

	retryMsg := dto.MediaRetryMsg{
		ID:       mediaJob.ID,
		Status:   "ERROR",
		ErrorMsg: processErr.Error(),
	}

	err = publishStatus(
		ctx,
		producer,
		cfg,
		cfg.UploadRetryQueue,
		retryMsg,
	)
	if err != nil {
		logger.Error(mediaJob.ID, "STATUS_PUBLISH_FAILED", err)
		if nackErr := NackRequeue(msg); nackErr != nil {
			logger.Error(mediaJob.ID, "NACK_REQUEUE_FAILED", nackErr)
		}
		return
	}

	logger.Stage(mediaJob.ID, "STATUS_SENT", "status=ERROR")

	if err := Nack(msg); err != nil {
		logger.Error(mediaJob.ID, "NACK_FAILED", err)
		if requeueErr := NackRequeue(msg); requeueErr != nil {
			logger.Error(mediaJob.ID, "NACK_REQUEUE_FAILED", requeueErr)
		}
		return
	}

	logger.Stage(mediaJob.ID, "NACKED", "")
}

func publishStatus(
	ctx context.Context,
	producer *Producer,
	cfg *config.Config,
	queue string,
	message dto.MediaRetryMsg,
) error {
	persisted := false

	for {
		if err := producer.Publish(queue, message); err == nil {
			if persisted {
				if removeErr := RemoveStatus(cfg, message); removeErr != nil {
					logger.Error(message.ID, "OUTBOX_REMOVE_FAILED", removeErr)
				}
			}
			return nil
		} else {
			logger.Error(message.ID, "STATUS_PUBLISH_RETRY", err)
		}

		if !persisted {
			if err := PersistStatus(cfg, queue, message); err != nil {
				logger.Error(message.ID, "OUTBOX_PERSIST_FAILED", err)
			} else {
				persisted = true
			}
		}

		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
