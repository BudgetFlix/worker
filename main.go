package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"worker/internal/config"
	"worker/internal/handler"
	"worker/internal/logger"
	"worker/internal/rabbitmq"
	"worker/internal/storage"
)

func main() {

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	cfg := config.Load()

	logger.Configure(cfg.LogEnabled)
	logger.Stage("", "WORKER_START", "log_enabled=%t", cfg.LogEnabled)

	recoverProcessingJobs(cfg)

	connection := mustRabbitConnection(cfg)
	defer connection.Close()

	consumer := rabbitmq.NewConsumer(
		connection,
	)

	msgs, err := consumer.Consume(
		cfg.UploadQueue,
	)

	if err != nil {
		log.Fatal(err)
	}

	producer := rabbitmq.NewProducer(
		connection,
	)

	progressPublisher := rabbitmq.NewProgressPublisher(
		connection,
		cfg.ProgressQueue,
	)

	if err := rabbitmq.FlushStatusOutbox(ctx, &cfg, producer); err != nil {
		logger.Error("", "OUTBOX_FLUSH_FAILED", err)
	}
	go rabbitmq.RetryStatusOutbox(ctx, &cfg, producer)

	go rabbitmq.Loop(
		ctx,
		msgs,
		handler.MediaHandler(progressPublisher),
		producer,
		&cfg,
	)

	waitShutdown(ctx)
}

func recoverProcessingJobs(
	cfg config.Config,
) {
	if err := storage.RecoverProcessingJobs(cfg); err != nil {
		logger.Error("", "RECOVERY_FAILED", err)
	}
}

func mustRabbitConnection(
	cfg config.Config,
) *rabbitmq.Connection {

	connection, err := rabbitmq.NewConnection(
		cfg.RabbitMQURL(),
	)

	if err != nil {
		log.Fatal(err)
	}

	return connection
}

func waitShutdown(
	ctx context.Context,
) {

	<-ctx.Done()

	logger.Stage("", "SHUTDOWN_START", "reason=signal")

	done := make(chan struct{})

	go func() {
		handler.PipelineWG.Wait()
		close(done)
	}()

	select {

	case <-done:
		logger.Stage("", "SHUTDOWN_DONE", "")

	case <-time.After(3 * time.Minute): // three minute for the testing
		logger.Stage("", "SHUTDOWN_TIMEOUT", "timeout=3m")
	}
}
