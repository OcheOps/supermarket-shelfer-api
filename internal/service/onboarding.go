package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type OnboardingService struct {
	repo  *repository.OnboardingRepository
	audit *AuditService
	log   *slog.Logger
}

func NewOnboardingService(repo *repository.OnboardingRepository, audit *AuditService, log *slog.Logger) *OnboardingService {
	return &OnboardingService{repo: repo, audit: audit, log: log}
}

// --- Onboarding summary DTO ---

type OnboardingSummary struct {
	BusinessProfile *domain.BusinessProfile  `json:"business_profile"`
	State           *domain.OnboardingState  `json:"state"`
	Checklist       []domain.ChecklistItem   `json:"checklist"`
	Readiness       domain.ReadinessSummary  `json:"readiness"`
}

func (s *OnboardingService) GetSummary(ctx context.Context, tenantID uuid.UUID) (*OnboardingSummary, error) {
	bp, err := s.repo.GetBusinessProfile(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	state, err := s.repo.GetOnboardingState(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	items, err := s.repo.GetChecklistItems(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []domain.ChecklistItem{}
	}

	// Build readiness from checklist
	readiness := buildReadiness(bp, items)

	// If no state exists, return a default
	if state == nil {
		state = &domain.OnboardingState{
			TenantID:        tenantID,
			Status:          domain.OnboardingNotStarted,
			ProgressPercent: 0,
		}
	}

	return &OnboardingSummary{
		BusinessProfile: bp,
		State:           state,
		Checklist:       items,
		Readiness:       readiness,
	}, nil
}

// --- Business profile ---

type UpdateBusinessProfileInput struct {
	TenantID     uuid.UUID `json:"-"`
	ActorID      uuid.UUID `json:"-"`
	BusinessName string    `json:"business_name"`
	BusinessType string    `json:"business_type"`
	Phone        string    `json:"phone"`
	Email        string    `json:"email"`
	Country      string    `json:"country"`
	State        string    `json:"state"`
	City         string    `json:"city"`
	Address      string    `json:"address"`
	Timezone     string    `json:"timezone"`
	Currency     string    `json:"currency"`
}

func (s *OnboardingService) UpdateBusinessProfile(ctx context.Context, req UpdateBusinessProfileInput) (*domain.BusinessProfile, error) {
	if req.BusinessName == "" {
		return nil, fmt.Errorf("%w: business_name is required", types.ErrInvalidInput)
	}

	now := timeutil.Now()
	currency := req.Currency
	if currency == "" {
		currency = "NGN"
	}

	bp := &domain.BusinessProfile{
		ID: id.New(), TenantID: req.TenantID,
		BusinessName: req.BusinessName, BusinessType: req.BusinessType,
		Phone: req.Phone, Email: req.Email,
		Country: req.Country, State: req.State, City: req.City, Address: req.Address,
		Timezone: req.Timezone, Currency: currency,
		CreatedAt: now, UpdatedAt: now,
	}

	if err := s.repo.UpsertBusinessProfile(ctx, bp); err != nil {
		return nil, fmt.Errorf("upsert business profile: %w", err)
	}

	s.audit.Record(ctx, req.TenantID, req.ActorID, "onboarding.profile_updated", "business_profile", bp.ID.String(), nil)
	s.log.Info("business profile updated", "tenant_id", req.TenantID)

	return bp, nil
}

// --- Recalculate ---

func (s *OnboardingService) Recalculate(ctx context.Context, tenantID uuid.UUID) (*OnboardingSummary, error) {
	facts, err := s.repo.GetTenantFacts(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("get tenant facts: %w", err)
	}

	now := timeutil.Now()
	emptyMeta := json.RawMessage("{}")

	// Map facts to checklist items
	checkItems := []struct {
		key       domain.ChecklistItemKey
		completed bool
	}{
		{domain.ItemAddBranch, facts.BranchCount > 0},
		{domain.ItemAddProducts, facts.ProductCount > 0},
		{domain.ItemOpeningStock, facts.HasOpeningStock},
		{domain.ItemAddCashier, facts.CashierCount > 0},
		{domain.ItemEnableWhatsApp, false}, // WhatsApp module not yet implemented
		{domain.ItemRegisterDevice, facts.DeviceCount > 0},
	}

	for _, ci := range checkItems {
		status := domain.ChecklistPending
		var completedAt *time.Time
		if ci.completed {
			status = domain.ChecklistCompleted
			t := now
			completedAt = &t
		}

		item := &domain.ChecklistItem{
			ID: id.New(), TenantID: tenantID, ItemKey: ci.key,
			Status: status, CompletedAt: completedAt,
			MetadataJSON: emptyMeta, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.repo.UpsertChecklistItem(ctx, item); err != nil {
			return nil, fmt.Errorf("upsert checklist %s: %w", ci.key, err)
		}
	}

	// Compute progress from required items only
	completedRequired := 0
	for _, ci := range checkItems {
		if !ci.completed {
			continue
		}
		for _, req := range domain.RequiredItems {
			if ci.key == req {
				completedRequired++
				break
			}
		}
	}

	totalRequired := len(domain.RequiredItems)
	progressPercent := 0
	if totalRequired > 0 {
		progressPercent = (completedRequired * 100) / totalRequired
	}

	// Determine status
	var status domain.OnboardingStatus
	var completedStateAt *time.Time
	currentStep := ""

	switch {
	case completedRequired == 0:
		status = domain.OnboardingNotStarted
		currentStep = string(domain.RequiredItems[0])
	case completedRequired >= totalRequired:
		status = domain.OnboardingCompleted
		t := now
		completedStateAt = &t
	default:
		status = domain.OnboardingInProgress
		// Find first incomplete required item
		for _, ci := range checkItems {
			if ci.completed {
				continue
			}
			for _, req := range domain.RequiredItems {
				if ci.key == req {
					currentStep = string(req)
					break
				}
			}
			if currentStep != "" {
				break
			}
		}
	}

	state := &domain.OnboardingState{
		ID: id.New(), TenantID: tenantID,
		Status: status, CurrentStep: currentStep,
		ProgressPercent: progressPercent, CompletedAt: completedStateAt,
		CreatedAt: now, UpdatedAt: now,
	}

	if err := s.repo.UpsertOnboardingState(ctx, state); err != nil {
		return nil, fmt.Errorf("upsert onboarding state: %w", err)
	}

	return s.GetSummary(ctx, tenantID)
}

// --- Admin ---

func (s *OnboardingService) GetAdminSummary(ctx context.Context) (*repository.OnboardingSummaryRow, error) {
	return s.repo.GetAdminSummary(ctx)
}

func (s *OnboardingService) GetAdminTenantOnboarding(ctx context.Context, tenantID uuid.UUID) (*OnboardingSummary, error) {
	return s.GetSummary(ctx, tenantID)
}

// --- helpers ---

func buildReadiness(bp *domain.BusinessProfile, items []domain.ChecklistItem) domain.ReadinessSummary {
	r := domain.ReadinessSummary{
		HasBusinessProfile: bp != nil,
	}

	m := map[domain.ChecklistItemKey]bool{}
	for _, item := range items {
		m[item.ItemKey] = item.Status == domain.ChecklistCompleted
	}

	r.HasBranch = m[domain.ItemAddBranch]
	r.HasProducts = m[domain.ItemAddProducts]
	r.HasOpeningStock = m[domain.ItemOpeningStock]
	r.HasCashier = m[domain.ItemAddCashier]
	r.HasWhatsApp = m[domain.ItemEnableWhatsApp]
	r.HasDevice = m[domain.ItemRegisterDevice]

	r.IsReadyForDesktop = r.HasBranch && r.HasProducts && r.HasOpeningStock && r.HasCashier
	r.IsReadyForReporting = r.HasBranch && r.HasProducts && r.HasDevice

	return r
}
