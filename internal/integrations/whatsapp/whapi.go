package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// WhapiProvider implements Provider using the Whapi.cloud WhatsApp API.
type WhapiProvider struct {
	apiToken string
	client   *http.Client
}

func NewWhapiProvider(apiToken string) *WhapiProvider {
	return &WhapiProvider{
		apiToken: apiToken,
		client:   &http.Client{Timeout: 10 * time.Second},
	}
}

func (p *WhapiProvider) Name() string { return "whapi" }

func (p *WhapiProvider) IsConfigured() bool { return p.apiToken != "" }

func (p *WhapiProvider) SendText(ctx context.Context, to string, body string) (string, error) {
	if !p.IsConfigured() {
		return "", fmt.Errorf("whapi provider not configured")
	}

	// Normalize phone: strip +, spaces, dashes. Convert 0xx to 234xx. Ensure no @s.whatsapp.net suffix.
	phone := strings.TrimSpace(to)
	phone = strings.ReplaceAll(phone, " ", "")
	phone = strings.ReplaceAll(phone, "-", "")
	phone = strings.ReplaceAll(phone, "+", "")
	phone = strings.TrimSuffix(phone, "@s.whatsapp.net")
	if strings.HasPrefix(phone, "0") && len(phone) >= 10 {
		phone = "234" + phone[1:]
	}

	payload := map[string]string{
		"to":   phone,
		"body": body,
	}

	jsonBody, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, "POST", "https://gate.whapi.cloud/messages/text", bytes.NewReader(jsonBody))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiToken)

	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("whapi request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("whapi error %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Sent    bool `json:"sent"`
		Message struct {
			ID string `json:"id"`
		} `json:"message"`
	}
	json.Unmarshal(respBody, &result)

	if !result.Sent {
		return "", fmt.Errorf("whapi: message not sent")
	}

	return result.Message.ID, nil
}
