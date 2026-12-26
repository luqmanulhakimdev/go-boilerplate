package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"

	"go-template/pkg/header"
	"go-template/pkg/metrics"
)

// Event is a standard domain event envelope published to Kafka.
type Event struct {
	EventID       string    `json:"event_id"`
	Type          string    `json:"type"`
	CorrelationID string    `json:"correlation_id,omitempty"`
	OccurredAt    time.Time `json:"occurred_at"`
	Payload       any       `json:"payload"`
}

// Publisher publishes domain events to a message broker.
type Publisher interface {
	Publish(ctx context.Context, topic, key, eventType string, payload any) error
	Close() error
}

// KafkaPublisher publishes JSON events to Kafka with correlation ID propagation.
type KafkaPublisher struct {
	writer  *kafka.Writer
	metrics *metrics.Metrics
}

// NewKafkaPublisher creates a Kafka event publisher.
func NewKafkaPublisher(brokers []string, m *metrics.Metrics) *KafkaPublisher {
	writer := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Balancer:     &kafka.LeastBytes{},
		BatchTimeout: 50 * time.Millisecond,
		RequiredAcks: kafka.RequireOne,
		Async:        false,
	}
	return &KafkaPublisher{
		writer:  writer,
		metrics: m,
	}
}

func (p *KafkaPublisher) Publish(ctx context.Context, topic, key, eventType string, payload any) error {
	cid := header.GetCorrelationID(ctx)
	evt := Event{
		EventID:       uuid.NewString(),
		Type:          eventType,
		CorrelationID: cid,
		OccurredAt:    time.Now().UTC(),
		Payload:       payload,
	}

	raw, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("marshal kafka event: %w", err)
	}

	msg := kafka.Message{
		Topic: topic,
		Key:   []byte(key),
		Value: raw,
		Time:  evt.OccurredAt,
		Headers: []kafka.Header{
			{Key: header.CorrelationID, Value: []byte(cid)},
			{Key: "X-Event-Type", Value: []byte(eventType)},
		},
	}

	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		if p.metrics != nil {
			p.metrics.KafkaEventsTotal.WithLabelValues("produce", topic, "error").Inc()
		}
		return fmt.Errorf("write kafka message: %w", err)
	}

	if p.metrics != nil {
		p.metrics.KafkaEventsTotal.WithLabelValues("produce", topic, "success").Inc()
	}
	slog.InfoContext(ctx, "kafka event published",
		slog.String("topic", topic),
		slog.String("event_type", eventType),
		slog.String("key", key),
	)
	return nil
}

func (p *KafkaPublisher) Close() error {
	return p.writer.Close()
}

// HandlerFunc handles a single consumed Kafka message.
type HandlerFunc func(ctx context.Context, msg kafka.Message) error

// KafkaConsumer reads messages from a Kafka topic in a consumer group.
type KafkaConsumer struct {
	reader  *kafka.Reader
	topic   string
	metrics *metrics.Metrics
}

// NewKafkaConsumer creates a new Kafka consumer group reader.
func NewKafkaConsumer(brokers []string, topic, groupID string, m *metrics.Metrics) *KafkaConsumer {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		Topic:          topic,
		GroupID:        groupID,
		MinBytes:       1e3,  // 1KB
		MaxBytes:       10e6, // 10MB
		CommitInterval: time.Second,
	})
	return &KafkaConsumer{
		reader:  reader,
		topic:   topic,
		metrics: m,
	}
}

// Start begins consuming messages until ctx is cancelled.
func (c *KafkaConsumer) Start(ctx context.Context, handler HandlerFunc) {
	slog.Info("kafka consumer started", slog.String("topic", c.topic))
	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				slog.Info("kafka consumer stopping", slog.String("topic", c.topic))
				return
			}
			slog.Error("kafka fetch message error", slog.String("topic", c.topic), slog.Any("error", err))
			time.Sleep(time.Second)
			continue
		}

		msgCtx := ctx
		for _, h := range msg.Headers {
			if h.Key == header.CorrelationID && len(h.Value) > 0 {
				msgCtx = header.WithCorrelationID(msgCtx, string(h.Value))
			}
		}

		if err := handler(msgCtx, msg); err != nil {
			if c.metrics != nil {
				c.metrics.KafkaEventsTotal.WithLabelValues("consume", c.topic, "error").Inc()
			}
			slog.ErrorContext(msgCtx, "kafka message handler failed",
				slog.String("topic", c.topic),
				slog.Int("partition", msg.Partition),
				slog.Int64("offset", msg.Offset),
				slog.Any("error", err),
			)
			continue
		}

		if err := c.reader.CommitMessages(msgCtx, msg); err != nil {
			slog.ErrorContext(msgCtx, "kafka commit message failed", slog.Any("error", err))
		}
		if c.metrics != nil {
			c.metrics.KafkaEventsTotal.WithLabelValues("consume", c.topic, "success").Inc()
		}
	}
}

func (c *KafkaConsumer) Close() error {
	return c.reader.Close()
}

// NoopPublisher is used when Kafka is disabled.
type NoopPublisher struct{}

func NewNoopPublisher() *NoopPublisher { return &NoopPublisher{} }

func (n *NoopPublisher) Publish(ctx context.Context, topic, key, eventType string, _ any) error {
	slog.DebugContext(ctx, "kafka disabled: skipping event publish",
		slog.String("topic", topic),
		slog.String("key", key),
		slog.String("event_type", eventType),
	)
	return nil
}

func (n *NoopPublisher) Close() error { return nil }
