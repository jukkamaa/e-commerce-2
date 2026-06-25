package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

// SyncEventBus is a synchronous EventBus implementation for unit and integration testing.
type SyncEventBus struct {
	mu       sync.RWMutex
	handlers map[string][]func(ctx context.Context, body []byte) error
}

// NewSyncEventBus returns a new SyncEventBus instance.
func NewSyncEventBus() *SyncEventBus {
	return &SyncEventBus{
		handlers: make(map[string][]func(ctx context.Context, body []byte) error),
	}
}

// Publish marshals payload and executes all matching subscription handlers synchronously.
func (b *SyncEventBus) Publish(ctx context.Context, exchange string, routingKey string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("sync bus marshal failed: %w", err)
	}

	b.mu.RLock()
	handlers, exists := b.handlers[routingKey]
	b.mu.RUnlock()

	if !exists || len(handlers) == 0 {
		// If no subscribers registered, just return nil.
		return nil
	}

	for _, handler := range handlers {
		if err := handler(ctx, body); err != nil {
			return fmt.Errorf("sync handler error for routing key %s: %w", routingKey, err)
		}
	}

	return nil
}

// Subscribe registers a subscription handler for a specific routing key.
func (b *SyncEventBus) Subscribe(queueName string, exchange string, routingKey string, handler func(ctx context.Context, body []byte) error) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.handlers[routingKey] = append(b.handlers[routingKey], handler)
	return nil
}

// Close is a no-op for SyncEventBus.
func (b *SyncEventBus) Close() error {
	return nil
}
