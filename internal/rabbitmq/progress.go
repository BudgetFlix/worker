package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"worker/internal/dto"
)

const progressPublishTimeout = 5 * time.Second

type ProgressPublisher struct {
	connection *Connection
	queue      string
}

func NewProgressPublisher(
	connection *Connection,
	queue string,
) *ProgressPublisher {

	return &ProgressPublisher{
		connection: connection,
		queue:      queue,
	}
}

func (p *ProgressPublisher) PublishProgress(
	ctx context.Context,
	jobID string,
	completed int,
) error {

	publishing, err := buildProgressPublishing(jobID, completed)
	if err != nil {
		return err
	}

	channel, err := p.connection.conn.Channel()
	if err != nil {
		return err
	}
	defer channel.Close()

	if _, err := channel.QueueDeclarePassive(
		p.queue,
		false,
		false,
		false,
		false,
		nil,
	); err != nil {
		return fmt.Errorf("verify progress queue %s: %w", p.queue, err)
	}

	publishCtx, cancel := context.WithTimeout(ctx, progressPublishTimeout)
	defer cancel()

	return channel.PublishWithContext(
		publishCtx,
		"",
		p.queue,
		false,
		false,
		publishing,
	)
}

func buildProgressPublishing(
	jobID string,
	completed int,
) (amqp.Publishing, error) {

	body, err := json.Marshal(dto.ProgressMsg{C: completed})
	if err != nil {
		return amqp.Publishing{}, err
	}

	return amqp.Publishing{
		ContentType:   "application/json",
		CorrelationId: jobID,
		DeliveryMode:  amqp.Transient,
		Body:          body,
	}, nil
}
