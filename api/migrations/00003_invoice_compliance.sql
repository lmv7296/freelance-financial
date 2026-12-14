-- +goose Up
-- SCRUM-41: legally complete invoices (Wet OB art. 35a).

-- Date the work was done or goods delivered ("Datum werkzaamheden").
-- Existing invoices get their invoice date, which is also the new default.
ALTER TABLE public.company_invoices ADD COLUMN delivery_date date;
UPDATE public.company_invoices SET delivery_date = issue_date WHERE delivery_date IS NULL;

-- Whether the invoice was issued under the KOR (kleineondernemersregeling:
-- no VAT charged, no seller VAT number needed). The company's KOR setting is
-- tax_profiles.uses_kor; it is copied here so old invoices stay correct if the
-- company later leaves the KOR.
ALTER TABLE public.company_invoices ADD COLUMN vat_exempt_kor boolean DEFAULT false NOT NULL;

-- Drafts get their number only when sent, so a draft has none yet.
-- The unique index from 00002 allows any number of NULLs.
ALTER TABLE public.company_invoices ALTER COLUMN invoice_number DROP NOT NULL;

-- +goose Down
UPDATE public.company_invoices SET invoice_number = 'CONCEPT-' || id WHERE invoice_number IS NULL;
ALTER TABLE public.company_invoices ALTER COLUMN invoice_number SET NOT NULL;
ALTER TABLE public.company_invoices DROP COLUMN vat_exempt_kor;
ALTER TABLE public.company_invoices DROP COLUMN delivery_date;
