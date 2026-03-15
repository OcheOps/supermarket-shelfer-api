package whatsapp

import "context"

// Provider is the abstraction over WhatsApp delivery services.
// Implementations handle actual message transport.
type Provider interface {
	// SendText sends a plain text message to the given phone number.
	// Returns a provider-specific message ID on success.
	SendText(ctx context.Context, to string, body string) (providerMsgID string, err error)

	// Name returns the provider identifier (e.g. "meta", "noop").
	Name() string

	// IsConfigured returns whether the provider has valid credentials.
	IsConfigured() bool
}

// NoopProvider is a development/test provider that logs but does not send.
type NoopProvider struct{}

func NewNoopProvider() *NoopProvider { return &NoopProvider{} }

func (p *NoopProvider) SendText(_ context.Context, _ string, _ string) (string, error) {
	return "noop-msg-id", nil
}

func (p *NoopProvider) Name() string        { return "noop" }
func (p *NoopProvider) IsConfigured() bool   { return true }
