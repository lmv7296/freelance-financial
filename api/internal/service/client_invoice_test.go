package service_test

import (
	"context"
	"errors"
	"testing"

	"go-freelancer/internal/model"
	"go-freelancer/internal/repository"
	"go-freelancer/internal/service"
)

// staleListRepo hides existing invoices from ListInvoices, like a request that
// checks for duplicates just before a concurrent request inserts the same number.
type staleListRepo struct {
	*repository.MemoryClientInvoiceRepository
}

func (r staleListRepo) ListInvoices(ctx context.Context, companyID string, clientID *string) ([]*model.Invoice, error) {
	return nil, nil
}

func TestCreateInvoice_ConcurrentDuplicateNumberIsReported(t *testing.T) {
	ctx := context.Background()
	const companyID = "comp_race"

	memRepo := repository.NewMemoryClientInvoiceRepository()
	clientRepo := staleListRepo{memRepo}
	svc := service.NewClientInvoiceService(clientRepo, repository.NewMemorySettingsRepository())

	client := &model.Client{ID: "cli_race", CompanyID: companyID, Name: "Jansen Bouw"}
	if err := memRepo.CreateClient(ctx, client); err != nil {
		t.Fatalf("create client: %v", err)
	}
	req := func(number string) *model.CreateInvoiceRequest {
		return &model.CreateInvoiceRequest{
			ClientID:      client.ID,
			InvoiceNumber: number,
			LineItems:     []model.InvoiceLineItem{{Description: "Werk", Quantity: 1, UnitPriceCents: 10000}},
		}
	}

	if _, err := svc.CreateInvoice(ctx, companyID, req("INV-2026-0001")); err != nil {
		t.Fatalf("first invoice: %v", err)
	}
	// The pre-check sees no invoices, so only the repository can catch this.
	_, err := svc.CreateInvoice(ctx, companyID, req("inv-2026-0001"))
	if !errors.Is(err, service.ErrInvoiceNumberTaken) {
		t.Fatalf("expected ErrInvoiceNumberTaken, got %v", err)
	}
}
