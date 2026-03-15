package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// MetaProvider implements Provider using the Meta WhatsApp Business Cloud API.
type MetaProvider struct {
	phoneNumberID string
	accessToken   string
	httpClient    *http.Client
}

func NewMetaProvider(phoneNumberID, accessToken string) *MetaProvider {
	return &MetaProvider{
		phoneNumberID: phoneNumberID,
		accessToken:   accessToken,
		httpClient:    &http.Client{},
	}
}

func (p *MetaProvider) Name() string { return "meta" }

func (p *MetaProvider) IsConfigured() bool {
	return p.phoneNumberID != "" && p.accessToken != ""
}

func (p *MetaProvider) SendText(ctx context.Context, to string, body string) (string, error) {
	if !p.IsConfigured() {
		return "", fmt.Errorf("meta provider not configured")
	}

	url := fmt.Sprintf("https://graph.facebook.com/v21.0/%s/messages", p.phoneNumberID)

	payload := map[string]any{
		"messaging_product": "whatsapp",
		"to":                to,
		"type":              "text",
		"text":              map[string]string{"body": body},
	}

	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(jsonBody))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+p.accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("meta API error %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(respBody, &result); err == nil && len(result.Messages) > 0 {
		return result.Messages[0].ID, nil
	}

	return "", nil
}
