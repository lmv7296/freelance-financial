-- +goose Up
-- An invoice number may be used only once per company (Wet OB art. 35a). The app
-- already checks this, case-insensitively, but two requests at the same time could
-- both pass that check. The database now enforces it.
DROP INDEX IF EXISTS public.idx_company_invoices_company_number;
CREATE UNIQUE INDEX idx_company_invoices_company_number
    ON public.company_invoices (company_id, lower(invoice_number));

-- +goose Down
DROP INDEX IF EXISTS public.idx_company_invoices_company_number;
CREATE INDEX idx_company_invoices_company_number
    ON public.company_invoices (company_id, invoice_number);
