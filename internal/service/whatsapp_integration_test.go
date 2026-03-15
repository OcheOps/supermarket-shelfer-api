//go:build integration

package service_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	waprovider "github.com/supermarket-shelfer/shelfer-api/internal/integrations/whatsapp"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/testutil"
)

func newWhatsAppService() *service.WhatsAppService {
	waRepo := repository.NewWhatsAppRepository(testDB.Pool)
	auditRepo := repository.NewAuditRepository(testDB.Pool)
	auditSvc := service.NewAuditService(auditRepo, testLog)
	provider := waprovider.NewNoopProvider()
	return service.NewWhatsAppService(waRepo, provider, auditSvc, testLog)
}

// Test 1: Create/update config
func TestWhatsApp_Config(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newWhatsAppService()

	cfg, err := svc.UpdateConfig(ctx, service.UpdateConfigInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		Enabled: true, Provider: "meta",
		BusinessPhoneNumberID: "12345", WabaID: "67890",
		DefaultCountryCode: "+234",
	})
	if err != nil {
		t.Fatalf("UpdateConfig: %v", err)
	}
	if !cfg.Enabled {
		t.Error("should be enabled")
	}
	if cfg.BusinessPhoneNumberID != "12345" {
		t.Errorf("phone_number_id = %q", cfg.BusinessPhoneNumberID)
	}

	// Update
	cfg2, _ := svc.UpdateConfig(ctx, service.UpdateConfigInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		Enabled: false, Provider: "meta",
	})
	if cfg2.Enabled {
		t.Error("should be disabled after update")
	}

	// Summary
	summary, _ := svc.GetSummary(ctx, seed.TenantID)
	if summary.Config == nil {
		t.Fatal("config should exist in summary")
	}
}

// Test 2: Add/list/update/deactivate recipients
func TestWhatsApp_Recipients(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, _ := testutil.SeedAll(ctx, testDB.Pool, 0)
	svc := newWhatsAppService()

	// Add
	rec, err := svc.AddRecipient(ctx, service.AddRecipientInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		Label: "Owner Phone", PhoneNumber: "+2348012345678",
		ReceivesDailySummary: true, ReceivesLowStockAlerts: true,
	})
	if err != nil {
		t.Fatalf("AddRecipient: %v", err)
	}
	if rec.PhoneNumber != "+2348012345678" {
		t.Errorf("phone = %q", rec.PhoneNumber)
	}

	// List
	recipients, _ := svc.ListRecipients(ctx, seed.TenantID)
	if len(recipients) != 1 {
		t.Errorf("recipients = %d, want 1", len(recipients))
	}

	// Update
	rec2, _ := svc.UpdateRecipient(ctx, service.UpdateRecipientInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		RecipientID: rec.ID, Label: "Updated Label", PhoneNumber: "+2348099999999",
		ReceivesDailySummary: true,
	})
	if rec2.Label != "Updated Label" {
		t.Errorf("label = %q", rec2.Label)
	}

	// Deactivate
	err = svc.DeactivateRecipient(ctx, seed.TenantID, seed.OwnerID, rec.ID)
	if err != nil {
		t.Fatalf("DeactivateRecipient: %v", err)
	}
}

// Test 3: Report settings
func TestWhatsApp_ReportSettings(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, _ := testutil.SeedAll(ctx, testDB.Pool, 0)
	svc := newWhatsAppService()

	summaryTime := "18:00"
	settings, err := svc.UpdateReportSettings(ctx, service.UpdateReportSettingsInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		DailySummaryEnabled: true, DailySummaryTime: &summaryTime,
		LowStockAlertsEnabled: true,
	})
	if err != nil {
		t.Fatalf("UpdateReportSettings: %v", err)
	}
	if !settings.DailySummaryEnabled {
		t.Error("daily_summary should be enabled")
	}
	if settings.DailySummaryTime == nil {
		t.Error("daily_summary_time should be set")
	}

	// In summary
	summary, _ := svc.GetSummary(ctx, seed.TenantID)
	if summary.Settings == nil {
		t.Fatal("settings should exist in summary")
	}
}

// Test 4: Test send logs outbound message
func TestWhatsApp_TestSend(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, _ := testutil.SeedAll(ctx, testDB.Pool, 0)
	svc := newWhatsAppService()

	// Enable config
	svc.UpdateConfig(ctx, service.UpdateConfigInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID, Enabled: true,
	})

	// Add recipient
	rec, _ := svc.AddRecipient(ctx, service.AddRecipientInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		PhoneNumber: "+2348012345678", ReceivesDailySummary: true,
	})

	// Send test
	msg, err := svc.TestSend(ctx, service.TestSendInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		RecipientID: rec.ID,
	})
	if err != nil {
		t.Fatalf("TestSend: %v", err)
	}
	if msg.Status != "sent" {
		t.Errorf("status = %q, want sent (noop provider)", msg.Status)
	}
	if msg.Provider != "noop" {
		t.Errorf("provider = %q, want noop", msg.Provider)
	}
	if msg.ProviderMessageID != "noop-msg-id" {
		t.Errorf("provider_msg_id = %q", msg.ProviderMessageID)
	}

	// Verify outbound message logged
	count, _ := testutil.CountRows(ctx, testDB.Pool, "outbound_messages")
	if count != 1 {
		t.Errorf("outbound_messages = %d, want 1", count)
	}
}

// Test 5: Not configured -> fails cleanly
func TestWhatsApp_NotConfigured(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, _ := testutil.SeedAll(ctx, testDB.Pool, 0)
	svc := newWhatsAppService()

	// Add recipient without enabling config
	rec, _ := svc.AddRecipient(ctx, service.AddRecipientInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		PhoneNumber: "+2348012345678",
	})

	// TestSend should fail
	_, err := svc.TestSend(ctx, service.TestSendInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		RecipientID: rec.ID,
	})
	if err == nil {
		t.Fatal("TestSend without config should fail")
	}
}

// Test 6: Tenant scoping
func TestWhatsApp_TenantScoping(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, _ := testutil.SeedAll(ctx, testDB.Pool, 0)
	svc := newWhatsAppService()

	rec, _ := svc.AddRecipient(ctx, service.AddRecipientInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		PhoneNumber: "+2348012345678",
	})

	// Wrong tenant can't update
	err := svc.DeactivateRecipient(ctx, uuid.New(), seed.OwnerID, rec.ID)
	if err == nil {
		t.Error("wrong tenant should fail")
	}
}

// Test 7: Admin message log visibility
func TestWhatsApp_AdminMessages(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, _ := testutil.SeedAll(ctx, testDB.Pool, 0)
	svc := newWhatsAppService()

	svc.UpdateConfig(ctx, service.UpdateConfigInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID, Enabled: true,
	})
	rec, _ := svc.AddRecipient(ctx, service.AddRecipientInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		PhoneNumber: "+2348012345678",
	})
	svc.TestSend(ctx, service.TestSendInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID, RecipientID: rec.ID,
	})

	messages, total, err := svc.AdminListMessages(ctx, nil, "", defaultParams())
	if err != nil {
		t.Fatalf("AdminListMessages: %v", err)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1", total)
	}
	if len(messages) != 1 {
		t.Errorf("messages = %d, want 1", len(messages))
	}
}
