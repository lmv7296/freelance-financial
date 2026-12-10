import { tokenStorage } from "./auth";
import { apiRequest } from "./client";
import { downloadFile } from "./download";

/**
 * Newest first (by issue date). Amounts are in cents; dates are YYYY-MM-DD.
 *
 * @typedef {{ description: string; quantity: number; unit_price_cents: number; total_cents?: number }} InvoiceLineItem
 *
 * @typedef {{
 *   id: string; invoice_number: string; client_id: string; client_name?: string;
 *   issue_date?: string; due_date?: string; paid_at?: string; currency?: string;
 *   status: "DRAFT" | "SENT" | "PAID" | "CANCELLED"; last_reminded_at?: string;
 *   description?: string; trade_type?: string; payment_method?: string;
 *   line_items: InvoiceLineItem[]; vat_rate?: number;
 *   subtotal_cents?: number; vat_amount_cents?: number; total_cents?: number;
 * }} Invoice
 *
 * @typedef {{
 *   client_id: string; line_items: InvoiceLineItem[];
 *   invoice_number?: string; issue_date?: string; due_date?: string;
 *   status?: "DRAFT" | "SENT" | "PAID"; vat_rate?: number;
 *   description?: string; trade_type?: string; payment_method?: string;
 * }} CreateInvoiceInput
 */

const auth = () => tokenStorage.getToken() || undefined;

export const invoicesApi = {
  /**
   * @param {{ client_id?: string }} [params]
   * @returns {Promise<{ invoices: Invoice[] }>}
   */
  list: async (params = {}) => {
    const query = params.client_id
      ? `?client_id=${encodeURIComponent(params.client_id)}`
      : "";
    return apiRequest(`/api/v1/invoices${query}`, {
      method: "GET",
      token: auth(),
    });
  },

  /**
   * The backend calculates the totals from the lines, and picks the next
   * invoice number (Settings → Invoices) when none is given.
   * @param {CreateInvoiceInput} input
   * @returns {Promise<{ invoice: Invoice }>}
   */
  create: async (input) =>
    apiRequest("/api/v1/invoices", {
      method: "POST",
      token: auth(),
      body: JSON.stringify(input),
    }),

  /**
   * Change status, due date or payment date. On a draft, the other fields
   * of CreateInvoiceInput can change too (the backend answers 409 otherwise).
   * A sent invoice can't go back to draft; cancel it instead.
   * @param {string} id
   * @param {Partial<CreateInvoiceInput> & { status?: Invoice["status"]; paid_at?: string }} input
   * @returns {Promise<{ invoice: Invoice }>}
   */
  update: async (id, input) =>
    apiRequest(`/api/v1/invoices/${encodeURIComponent(id)}`, {
      method: "PATCH",
      token: auth(),
      body: JSON.stringify(input),
    }),

  /** Deletes a draft (sent invoices can only be cancelled) */
  remove: async (id) =>
    apiRequest(`/api/v1/invoices/${encodeURIComponent(id)}`, {
      method: "DELETE",
      token: auth(),
    }),

  /**
   * The link the client opens to see and pay the invoice, without an account.
   * The same link every time; not available for drafts and cancelled invoices.
   * @param {string} id
   * @returns {Promise<{ url: string }>}
   */
  share: async (id) =>
    apiRequest(`/api/v1/invoices/${encodeURIComponent(id)}/share`, {
      method: "POST",
      token: auth(),
    }),

  /**
   * Emails the client a payment reminder with the PDF and the payment link.
   * @param {string} id
   * @param {{ lang?: "nl" | "en" }} [options]
   * @returns {Promise<{ invoice: Invoice }>}
   */
  sendReminder: async (id, { lang } = {}) =>
    apiRequest(`/api/v1/invoices/${encodeURIComponent(id)}/reminder`, {
      method: "POST",
      token: auth(),
      body: JSON.stringify({ lang }),
    }),

  /** Saves the invoice PDF to the user's downloads */
  downloadPdf: async (invoice, { lang } = {}) =>
    downloadFile(
      `/api/v1/invoices/${encodeURIComponent(invoice.id)}/pdf${lang ? `?lang=${lang}` : ""}`,
      `${invoice.invoice_number || "factuur"}.pdf`,
    ),

  /**
   * Saves the invoices as CSV (semicolons, for Excel).
   * @param {{ status?: "DRAFT" | "SENT" | "PAID" | "CANCELLED" | "OVERDUE" }} [filter]
   */
  exportCsv: async ({ status } = {}) =>
    downloadFile(
      `/api/v1/invoices/export${status ? `?status=${status}` : ""}`,
      "facturen.csv",
    ),
};

/** For the client's /pay/<token> page: no login needed */
export const publicInvoiceApi = {
  /**
   * @param {string} token
   * @returns {Promise<{
   *   invoice: Invoice; payment_reference: string;
   *   company: { name: string; street?: string; postal_code?: string; city?: string; email?: string; phone?: string; kvk_number?: string; vat_number?: string; iban?: string; iban_holder_name?: string };
   *   client: { name: string; contact_person?: string; address_line1?: string; address_line2?: string; vat_number?: string };
   * }>}
   */
  get: async (token) =>
    apiRequest(`/api/v1/public/invoices/${encodeURIComponent(token)}`, {
      method: "GET",
      skipAuthRedirect: true,
    }),

  /** Link that downloads the PDF (same origin through the /api proxy) */
  pdfUrl: (token, lang) =>
    `/api/v1/public/invoices/${encodeURIComponent(token)}/pdf${lang ? `?lang=${lang}` : ""}`,
};
