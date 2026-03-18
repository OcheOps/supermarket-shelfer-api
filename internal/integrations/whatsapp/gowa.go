package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/supermarket-shelfer/shelfer-api/internal/platform/phone"
)

// GowaProvider implements Provider using the GOWA self-hosted WhatsApp API.
type GowaProvider struct {
	baseURL  string
	deviceID string
	client   *http.Client
}

func NewGowaProvider(baseURL, deviceID string) *GowaProvider {
	return &GowaProvider{
		baseURL:  baseURL,
		deviceID: deviceID,
		client:   &http.Client{Timeout: 10 * time.Second},
	}
}

func (p *GowaProvider) Name() string { return "gowa" }

func (p *GowaProvider) IsConfigured() bool {
	return p.baseURL != "" && p.deviceID != ""
}

func (p *GowaProvider) SendText(ctx context.Context, to string, body string) (string, error) {
	if !p.IsConfigured() {
		return "", fmt.Errorf("gowa provider not configured")
	}

	jid := phone.NormalizeForWhatsApp(to)

	payload := map[string]string{
		"phone":   jid,
		"message": body,
	}

	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal payload: %w", err)
	}

	url := p.baseURL + "/send/message"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(jsonBody))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Device-Id", p.deviceID)

	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("gowa request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("gowa error %d: %s", resp.StatusCode, string(respBody))
	}

	// Try to extract message ID from response
	var result struct {
		MessageID string `json:"message_id"`
		ID        string `json:"id"`
	}
	json.Unmarshal(respBody, &result)

	msgID := result.MessageID
	if msgID == "" {
		msgID = result.ID
	}
	if msgID == "" {
		msgID = fmt.Sprintf("gowa-%d", time.Now().UnixMilli())
	}

	return msgID, nil
}
