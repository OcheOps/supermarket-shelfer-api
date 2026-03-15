package sse

import (
	"encoding/json"
	"sync"

	"github.com/google/uuid"
)

// Event represents a server-sent event pushed to connected dashboard clients.
type Event struct {
	Type     string `json:"type"`               // e.g. "sale.created", "inventory.updated"
	TenantID string `json:"tenant_id"`
	Payload  any    `json:"payload"`
}

// client is an SSE subscriber identified by tenant.
type client struct {
	tenantID uuid.UUID
	ch       chan []byte
}

// Broker manages SSE client subscriptions and event fan-out.
// Clients subscribe per tenant. Events are only sent to clients
// matching the event's tenant ID.
type Broker struct {
	mu      sync.RWMutex
	clients map[*client]struct{}
}

func NewBroker() *Broker {
	return &Broker{
		clients: make(map[*client]struct{}),
	}
}

// Subscribe registers a new client for the given tenant and returns
// a channel that will receive serialized SSE data lines.
// Call Unsubscribe when the client disconnects.
func (b *Broker) Subscribe(tenantID uuid.UUID) *client {
	c := &client{
		tenantID: tenantID,
		ch:       make(chan []byte, 64),
	}
	b.mu.Lock()
	b.clients[c] = struct{}{}
	b.mu.Unlock()
	return c
}

func (b *Broker) Unsubscribe(c *client) {
	b.mu.Lock()
	delete(b.clients, c)
	b.mu.Unlock()
	close(c.ch)
}

// Chan returns the client's event channel.
func (c *client) Chan() <-chan []byte {
	return c.ch
}

// Publish sends an event to all clients subscribed to the matching tenant.
func (b *Broker) Publish(tenantID uuid.UUID, eventType string, payload any) {
	evt := Event{
		Type:     eventType,
		TenantID: tenantID.String(),
		Payload:  payload,
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return
	}

	b.mu.RLock()
	defer b.mu.RUnlock()

	for c := range b.clients {
		if c.tenantID != tenantID {
			continue
		}
		// Non-blocking send; drop if client buffer is full
		select {
		case c.ch <- data:
		default:
		}
	}
}
