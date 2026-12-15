package rabbitmq

import (
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"
)

func TestBuildProgressPublishing(t *testing.T) {
	publishing, err := buildProgressPublishing("job-123", 7)
	if err != nil {
		t.Fatal(err)
	}

	if publishing.ContentType != "application/json" {
		t.Fatalf("expected application/json content type, got %q", publishing.ContentType)
	}
	if publishing.CorrelationId != "job-123" {
		t.Fatalf("expected correlation id job-123, got %q", publishing.CorrelationId)
	}
	if publishing.DeliveryMode != amqp.Transient {
		t.Fatalf("expected transient delivery mode, got %d", publishing.DeliveryMode)
	}
	if string(publishing.Body) != `{"c":7}` {
		t.Fatalf("expected progress body {\"c\":7}, got %s", publishing.Body)
	}
}
