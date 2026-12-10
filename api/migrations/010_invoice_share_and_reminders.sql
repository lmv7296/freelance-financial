-- 010_invoice_share_and_reminders.sql
-- Invoices get a private link the client can open without an account
-- (/pay/<token>), and remember when the last payment reminder went out.

ALTER TABLE company_invoices
    ADD COLUMN IF NOT EXISTS public_token VARCHAR(64),
    ADD COLUMN IF NOT EXISTS last_reminded_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS idx_company_invoices_public_token
    ON company_invoices(public_token)
    WHERE public_token IS NOT NULL;
