-- +goose Up
-- Baseline: the schema the API uses, taken from the development database on
-- 2026-12-14 (after legacy migrations 001-009, see migrations/legacy/).
-- Tables left over from the old Node backend (expenses, invoices, invoice_items,
-- otp_codes, tax_declarations, whatsapp_messages_log) are not part of it.
-- An existing database that already has this schema is marked as migrated with
-- `go run ./cmd/migrate baseline` instead of running this file.

CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public;

-- Name: clients; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.clients (
    id character varying(64) NOT NULL,
    company_id character varying(64) NOT NULL,
    name character varying(255) NOT NULL,
    email character varying(255),
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    type character varying(20) DEFAULT 'particulier'::character varying NOT NULL,
    phone character varying(32),
    kvk_number character varying(8),
    vat_number character varying(20),
    contact_person character varying(255),
    address_line1 character varying(255),
    address_line2 character varying(255),
    site_note text,
    CONSTRAINT chk_clients_type CHECK (((type)::text = ANY ((ARRAY['particulier'::character varying, 'bedrijf'::character varying])::text[])))
);

-- Name: companies; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.companies (
    id character varying(64) NOT NULL,
    name character varying(255),
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    trade_name character varying(255),
    legal_form character varying(20),
    tax_regime character varying(50),
    started_on date,
    kvk_number character varying(8),
    kvk_branch_number character varying(12),
    vat_number character varying(30),
    rsin character varying(9),
    street character varying(255),
    postal_code character varying(20),
    city character varying(100),
    country character(2) DEFAULT 'NL'::bpchar NOT NULL,
    email character varying(255),
    phone character varying(50),
    website character varying(255),
    iban character varying(34),
    iban_holder_name character varying(255),
    logo_path character varying(500),
    CONSTRAINT companies_country_check CHECK ((country ~ '^[A-Z]{2}$'::text)),
    CONSTRAINT companies_kvk_branch_check CHECK (((kvk_branch_number)::text ~ '^[0-9]{12}$'::text)),
    CONSTRAINT companies_kvk_number_check CHECK (((kvk_number)::text ~ '^[0-9]{8}$'::text)),
    CONSTRAINT companies_legal_form_check CHECK (((legal_form)::text = ANY ((ARRAY['eenmanszaak'::character varying, 'vof'::character varying, 'bv'::character varying])::text[]))),
    CONSTRAINT companies_rsin_check CHECK (((rsin)::text ~ '^[0-9]{9}$'::text))
);

-- Name: company_expenses; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.company_expenses (
    id character varying(64) NOT NULL,
    company_id character varying(64) NOT NULL,
    status character varying(32) DEFAULT 'approved'::character varying NOT NULL,
    source character varying(32) DEFAULT 'manual'::character varying NOT NULL,
    sender_name character varying(255),
    sender_phone character varying(64),
    merchant_name character varying(255) NOT NULL,
    merchant_address text,
    receipt_date date,
    payment_method character varying(64),
    category character varying(128),
    currency character varying(3) DEFAULT 'EUR'::character varying NOT NULL,
    subtotal_cents bigint,
    vat_cents bigint,
    total_cents bigint NOT NULL,
    vat_lines jsonb DEFAULT '[]'::jsonb NOT NULL,
    line_items jsonb DEFAULT '[]'::jsonb NOT NULL,
    receipt_url text DEFAULT ''::text NOT NULL,
    receipt_content_type character varying(128),
    receipt_file_path text,
    extraction_confidence numeric(3,2),
    client_id character varying(64),
    invoice_id character varying(64),
    notes text,
    rejection_reason text,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP
);

-- Name: company_invoices; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.company_invoices (
    id character varying(64) NOT NULL,
    company_id character varying(64) NOT NULL,
    client_id character varying(64),
    invoice_number character varying(64) NOT NULL,
    issue_date date DEFAULT CURRENT_DATE NOT NULL,
    subtotal_cents bigint DEFAULT 0 NOT NULL,
    vat_cents bigint DEFAULT 0 NOT NULL,
    total_cents bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    status character varying(20) DEFAULT 'SENT'::character varying NOT NULL,
    due_date date DEFAULT CURRENT_DATE NOT NULL,
    paid_at date,
    currency character varying(3) DEFAULT 'EUR'::character varying NOT NULL,
    description text,
    trade_type character varying(64),
    payment_method character varying(64),
    vat_rate numeric(5,2) DEFAULT 21 NOT NULL,
    line_items jsonb DEFAULT '[]'::jsonb NOT NULL,
    public_token character varying(64),
    last_reminded_at timestamp with time zone,
    CONSTRAINT chk_company_invoices_status CHECK (((status)::text = ANY ((ARRAY['DRAFT'::character varying, 'SENT'::character varying, 'PAID'::character varying, 'CANCELLED'::character varying])::text[])))
);

-- Name: company_lists; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.company_lists (
    company_id character varying(64) NOT NULL,
    merchants jsonb DEFAULT '[]'::jsonb NOT NULL,
    categories jsonb DEFAULT '[]'::jsonb NOT NULL,
    payment_methods jsonb DEFAULT '[]'::jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP
);

-- Name: email_verification_tokens; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.email_verification_tokens (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    token_hash character varying(64) NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

-- Name: invoice_defaults; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.invoice_defaults (
    company_id character varying(64) NOT NULL,
    payment_term_days integer DEFAULT 14 NOT NULL,
    number_prefix character varying(50) DEFAULT 'FACT-'::character varying NOT NULL,
    next_number integer DEFAULT 1 NOT NULL,
    number_padding integer DEFAULT 4 NOT NULL,
    default_vat_rate numeric(5,2) DEFAULT 21 NOT NULL,
    default_payment_method character varying(50) DEFAULT 'PIN / Betaalpas'::character varying NOT NULL,
    footer_text text DEFAULT ''::text NOT NULL,
    updated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP
);

-- Name: sessions; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    refresh_token_hash character varying(255),
    user_agent text,
    ip_address character varying(45),
    expires_at timestamp with time zone NOT NULL,
    revoked boolean DEFAULT false,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    token_hash character varying(64)
);

-- Name: tax_exports; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.tax_exports (
    id character varying(64) NOT NULL,
    company_id character varying(64) NOT NULL,
    tax_year integer NOT NULL,
    period_key character varying(50) NOT NULL,
    period_label character varying(100) NOT NULL,
    formats jsonb NOT NULL,
    status character varying(30) DEFAULT 'pending'::character varying NOT NULL,
    download_url text,
    sent_to character varying(255),
    error text,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP
);

-- Name: tax_profiles; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.tax_profiles (
    company_id character varying(64) NOT NULL,
    vat_filing_frequency character varying(20) DEFAULT 'quarter'::character varying NOT NULL,
    uses_kor boolean DEFAULT false NOT NULL,
    meets_hours_criterion boolean,
    is_starter boolean DEFAULT false NOT NULL,
    reached_aow_age boolean DEFAULT false NOT NULL,
    other_box1_income_cents bigint,
    provisional_assessment_monthly_cents bigint,
    accountant_name character varying(255),
    accountant_email character varying(255),
    default_export_formats jsonb DEFAULT '["xlsx", "receipts_zip"]'::jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP
);

-- Name: tax_rules; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.tax_rules (
    id uuid NOT NULL,
    tax_year integer NOT NULL,
    jurisdiction text DEFAULT 'NL'::text NOT NULL,
    legal_form text,
    key text NOT NULL,
    label text NOT NULL,
    value_type text NOT NULL,
    value jsonb NOT NULL,
    conditions jsonb DEFAULT '{}'::jsonb NOT NULL,
    source_url text NOT NULL,
    verified_at date NOT NULL,
    valid_from date,
    valid_to date
);

-- Name: user_preferences; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.user_preferences (
    user_id uuid NOT NULL,
    language character varying(10) DEFAULT 'nl'::character varying NOT NULL,
    theme character varying(20) DEFAULT 'system'::character varying NOT NULL,
    notifications jsonb DEFAULT '{}'::jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP
);

-- Name: users; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    phone_number character varying(30),
    email character varying(255) NOT NULL,
    full_name character varying(255),
    password_hash character varying(255),
    country character varying(2),
    is_verified boolean DEFAULT false,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
    company_id character varying(64),
    role character varying(20) DEFAULT 'owner'::character varying NOT NULL,
    CONSTRAINT users_role_check CHECK (((role)::text = ANY ((ARRAY['owner'::character varying, 'member'::character varying])::text[])))
);

-- Name: whatsapp_senders; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.whatsapp_senders (
    id character varying(50) NOT NULL,
    company_id character varying(64) NOT NULL,
    name character varying(255) NOT NULL,
    phone character varying(50) NOT NULL,
    active boolean DEFAULT true NOT NULL,
    receipts_count integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP
);

-- Name: clients clients_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.clients
    ADD CONSTRAINT clients_pkey PRIMARY KEY (id);

-- Name: companies companies_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.companies
    ADD CONSTRAINT companies_pkey PRIMARY KEY (id);

-- Name: company_expenses company_expenses_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.company_expenses
    ADD CONSTRAINT company_expenses_pkey PRIMARY KEY (id);

-- Name: company_invoices company_invoices_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.company_invoices
    ADD CONSTRAINT company_invoices_pkey PRIMARY KEY (id);

-- Name: company_lists company_lists_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.company_lists
    ADD CONSTRAINT company_lists_pkey PRIMARY KEY (company_id);

-- Name: email_verification_tokens email_verification_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.email_verification_tokens
    ADD CONSTRAINT email_verification_tokens_pkey PRIMARY KEY (id);

-- Name: email_verification_tokens email_verification_tokens_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.email_verification_tokens
    ADD CONSTRAINT email_verification_tokens_token_hash_key UNIQUE (token_hash);

-- Name: invoice_defaults invoice_defaults_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.invoice_defaults
    ADD CONSTRAINT invoice_defaults_pkey PRIMARY KEY (company_id);

-- Name: sessions sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_pkey PRIMARY KEY (id);

-- Name: tax_exports tax_exports_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.tax_exports
    ADD CONSTRAINT tax_exports_pkey PRIMARY KEY (id);

-- Name: tax_profiles tax_profiles_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.tax_profiles
    ADD CONSTRAINT tax_profiles_pkey PRIMARY KEY (company_id);

-- Name: tax_rules tax_rules_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.tax_rules
    ADD CONSTRAINT tax_rules_pkey PRIMARY KEY (id);

-- Name: email_verification_tokens uq_email_verification_user; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.email_verification_tokens
    ADD CONSTRAINT uq_email_verification_user UNIQUE (user_id);

-- Name: whatsapp_senders uq_whatsapp_senders_company_phone; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.whatsapp_senders
    ADD CONSTRAINT uq_whatsapp_senders_company_phone UNIQUE (company_id, phone);

-- Name: user_preferences user_preferences_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.user_preferences
    ADD CONSTRAINT user_preferences_pkey PRIMARY KEY (user_id);

-- Name: users users_email_key; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_email_key UNIQUE (email);

-- Name: users users_phone_number_key; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_phone_number_key UNIQUE (phone_number);

-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);

-- Name: whatsapp_senders whatsapp_senders_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.whatsapp_senders
    ADD CONSTRAINT whatsapp_senders_pkey PRIMARY KEY (id);

-- Name: companies_kvk_number_key; Type: INDEX; Schema: public; Owner: -

CREATE UNIQUE INDEX companies_kvk_number_key ON public.companies USING btree (kvk_number) WHERE (kvk_number IS NOT NULL);

-- Name: idx_clients_company_id; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_clients_company_id ON public.clients USING btree (company_id);

-- Name: idx_company_expenses_company_id; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_company_expenses_company_id ON public.company_expenses USING btree (company_id);

-- Name: idx_company_expenses_created_at; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_company_expenses_created_at ON public.company_expenses USING btree (created_at);

-- Name: idx_company_expenses_receipt_date; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_company_expenses_receipt_date ON public.company_expenses USING btree (receipt_date);

-- Name: idx_company_expenses_status; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_company_expenses_status ON public.company_expenses USING btree (status);

-- Name: idx_company_invoices_client_id; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_company_invoices_client_id ON public.company_invoices USING btree (client_id);

-- Name: idx_company_invoices_company_id; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_company_invoices_company_id ON public.company_invoices USING btree (company_id);

-- Name: idx_company_invoices_company_number; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_company_invoices_company_number ON public.company_invoices USING btree (company_id, invoice_number);

-- Name: idx_company_invoices_due_date; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_company_invoices_due_date ON public.company_invoices USING btree (due_date);

-- Name: idx_company_invoices_public_token; Type: INDEX; Schema: public; Owner: -

CREATE UNIQUE INDEX idx_company_invoices_public_token ON public.company_invoices USING btree (public_token) WHERE (public_token IS NOT NULL);

-- Name: idx_company_invoices_status; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_company_invoices_status ON public.company_invoices USING btree (status);

-- Name: idx_email_verification_token_hash; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_email_verification_token_hash ON public.email_verification_tokens USING btree (token_hash);

-- Name: idx_sessions_token_hash; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_sessions_token_hash ON public.sessions USING btree (token_hash);

-- Name: idx_sessions_user; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_sessions_user ON public.sessions USING btree (user_id);

-- Name: idx_tax_exports_company_year; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_tax_exports_company_year ON public.tax_exports USING btree (company_id, tax_year);

-- Name: idx_tax_rules_lookup; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_tax_rules_lookup ON public.tax_rules USING btree (tax_year, legal_form, key);

-- Name: idx_users_company_id; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_users_company_id ON public.users USING btree (company_id);

-- Name: idx_users_email; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_users_email ON public.users USING btree (email);

-- Name: idx_users_phone; Type: INDEX; Schema: public; Owner: -

CREATE INDEX idx_users_phone ON public.users USING btree (phone_number);

-- Name: clients clients_company_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.clients
    ADD CONSTRAINT clients_company_id_fkey FOREIGN KEY (company_id) REFERENCES public.companies(id) ON DELETE CASCADE;

-- Name: company_expenses company_expenses_client_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.company_expenses
    ADD CONSTRAINT company_expenses_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.clients(id) ON DELETE SET NULL;

-- Name: company_expenses company_expenses_company_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.company_expenses
    ADD CONSTRAINT company_expenses_company_id_fkey FOREIGN KEY (company_id) REFERENCES public.companies(id) ON DELETE CASCADE;

-- Name: company_expenses company_expenses_invoice_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.company_expenses
    ADD CONSTRAINT company_expenses_invoice_id_fkey FOREIGN KEY (invoice_id) REFERENCES public.company_invoices(id) ON DELETE SET NULL;

-- Name: company_invoices company_invoices_client_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.company_invoices
    ADD CONSTRAINT company_invoices_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.clients(id) ON DELETE SET NULL;

-- Name: company_invoices company_invoices_company_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.company_invoices
    ADD CONSTRAINT company_invoices_company_id_fkey FOREIGN KEY (company_id) REFERENCES public.companies(id) ON DELETE CASCADE;

-- Name: company_lists company_lists_company_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.company_lists
    ADD CONSTRAINT company_lists_company_id_fkey FOREIGN KEY (company_id) REFERENCES public.companies(id) ON DELETE CASCADE;

-- Name: email_verification_tokens email_verification_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.email_verification_tokens
    ADD CONSTRAINT email_verification_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

-- Name: invoice_defaults invoice_defaults_company_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.invoice_defaults
    ADD CONSTRAINT invoice_defaults_company_id_fkey FOREIGN KEY (company_id) REFERENCES public.companies(id) ON DELETE CASCADE;

-- Name: sessions sessions_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

-- Name: tax_exports tax_exports_company_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.tax_exports
    ADD CONSTRAINT tax_exports_company_id_fkey FOREIGN KEY (company_id) REFERENCES public.companies(id) ON DELETE CASCADE;

-- Name: tax_profiles tax_profiles_company_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.tax_profiles
    ADD CONSTRAINT tax_profiles_company_id_fkey FOREIGN KEY (company_id) REFERENCES public.companies(id) ON DELETE CASCADE;

-- Name: user_preferences user_preferences_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.user_preferences
    ADD CONSTRAINT user_preferences_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

-- Name: whatsapp_senders whatsapp_senders_company_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.whatsapp_senders
    ADD CONSTRAINT whatsapp_senders_company_id_fkey FOREIGN KEY (company_id) REFERENCES public.companies(id) ON DELETE CASCADE;

-- +goose Down
-- The baseline is not reversible: dropping it would delete all data.
SELECT 'down migration for the baseline is not supported';
