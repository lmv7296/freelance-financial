"use client";

import {
  Check,
  CheckCircle2,
  Copy,
  Download,
  FileX2,
  Landmark,
  Loader2,
} from "lucide-react";
import { useParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { buttonVariants } from "@/components/ui/button";
import { publicInvoiceApi } from "@/lib/api/invoices";
import { formatDate } from "@/lib/dateUtils";
import { formatEuro } from "@/lib/formatCurrency";
import { usePreferences } from "@/lib/preferences/PreferencesContext";
import { cn } from "@/lib/utils";

/**
 * The page a client opens from the invoice's payment link: /pay/<token>.
 * No account needed; the token in the link is the key. Shows the invoice and
 * how to pay it by bank transfer, with the PDF to download.
 */
export default function PayInvoicePage() {
  return (
    <Suspense fallback={<Loading />}>
      <PayInvoice />
    </Suspense>
  );
}

function Loading() {
  return (
    <div className="flex min-h-screen items-center justify-center bg-background">
      <Loader2 className="size-7 animate-spin text-muted-foreground" />
    </div>
  );
}

const euro = (cents) => formatEuro((cents ?? 0) / 100);

function localToday() {
  const d = new Date();
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

function PayInvoice() {
  const { token } = useParams();
  const { t, language } = usePreferences();
  const [state, setState] = useState({ status: "loading" });

  useEffect(() => {
    let cancelled = false;
    publicInvoiceApi
      .get(token)
      .then((data) => {
        if (!cancelled)
          setState({ status: "ready", data, today: localToday() });
      })
      .catch((err) => {
        if (!cancelled)
          setState({ status: err?.status === 404 ? "notFound" : "error" });
      });
    return () => {
      cancelled = true;
    };
  }, [token]);

  if (state.status === "loading") return <Loading />;
  if (state.status !== "ready") {
    return (
      <Shell>
        <div className="flex flex-col items-center gap-3 py-10 text-center">
          <FileX2 className="size-9 text-muted-foreground" />
          <h1 className="text-lg font-bold">
            {t(
              state.status === "notFound"
                ? "pay.notFoundTitle"
                : "pay.errorTitle",
            )}
          </h1>
          <p className="max-w-sm text-sm text-muted-foreground">
            {t(
              state.status === "notFound"
                ? "pay.notFoundText"
                : "pay.errorText",
            )}
          </p>
        </div>
      </Shell>
    );
  }

  const { invoice, company, client, payment_reference } = state.data;
  const isPaid = invoice.status === "PAID";
  const isOverdue =
    !isPaid && invoice.due_date && invoice.due_date < state.today;
  const address = [
    company.street,
    [company.postal_code, company.city].filter(Boolean).join(" "),
  ].filter(Boolean);

  return (
    <Shell>
      {/* Who it's from and the status */}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
            {t("pay.invoiceFrom")}
          </p>
          <h1 className="text-xl font-extrabold tracking-tight">
            {company.name || "—"}
          </h1>
          {address.map((line) => (
            <p key={line} className="text-xs text-muted-foreground">
              {line}
            </p>
          ))}
        </div>
        <span
          className={cn(
            "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-semibold",
            isPaid
              ? "border-emerald-500/25 bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
              : isOverdue
                ? "border-rose-500/25 bg-rose-500/15 text-rose-700 dark:text-rose-300"
                : "border-amber-500/25 bg-amber-500/15 text-amber-700 dark:text-amber-300",
          )}
        >
          {t(isPaid ? "pay.paid" : isOverdue ? "pay.overdue" : "pay.open")}
        </span>
      </div>

      {/* Amount */}
      <div className="mt-6 rounded-2xl border border-border/70 bg-muted/40 p-5">
        <p className="text-xs text-muted-foreground">
          {t("pay.invoiceNumber", { id: invoice.invoice_number })}
        </p>
        <p className="mt-1 font-mono text-3xl font-bold tabular-nums">
          {euro(invoice.total_cents)}
        </p>
        <p className="mt-1 text-xs text-muted-foreground">
          {isPaid
            ? t("pay.paidOn", { date: formatDate(invoice.paid_at) })
            : t("pay.dueOn", { date: formatDate(invoice.due_date) })}
        </p>
      </div>

      {isPaid ? (
        <div className="mt-4 flex items-center gap-2 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-800 dark:text-emerald-200">
          <CheckCircle2 className="size-4 shrink-0" />
          {t("pay.thanks")}
        </div>
      ) : (
        <section className="mt-4 rounded-2xl border border-border/70 p-5">
          <h2 className="flex items-center gap-2 text-sm font-semibold">
            <Landmark className="size-4" />
            {t("pay.transferTitle")}
          </h2>
          {company.iban ? (
            <dl className="mt-3 space-y-2">
              <CopyRow
                label={t("pay.amount")}
                value={euro(invoice.total_cents)}
                t={t}
              />
              <CopyRow label={t("pay.iban")} value={company.iban} t={t} mono />
              <CopyRow
                label={t("pay.holder")}
                value={company.iban_holder_name}
                t={t}
              />
              <CopyRow
                label={t("pay.reference")}
                value={payment_reference}
                t={t}
                mono
              />
            </dl>
          ) : (
            <p className="mt-2 text-sm text-muted-foreground">
              {t("pay.noIban", { email: company.email || "" })}
            </p>
          )}
        </section>
      )}

      {/* The invoice itself */}
      <section className="mt-6">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h2 className="text-sm font-semibold">{t("pay.detailsTitle")}</h2>
          <p className="text-xs text-muted-foreground">
            {t("pay.issuedOn", { date: formatDate(invoice.issue_date) })}
            {" · "}
            {t("pay.billedTo", { name: client.name })}
          </p>
        </div>
        {invoice.description && (
          <p className="mt-1 text-xs text-muted-foreground">
            {invoice.description}
          </p>
        )}
        <div className="mt-3 overflow-hidden rounded-xl border border-border/70">
          <table className="w-full text-sm">
            <thead className="bg-muted/50 text-xs text-muted-foreground">
              <tr>
                <th className="px-3 py-2 text-left font-medium">
                  {t("pay.line")}
                </th>
                <th className="px-3 py-2 text-right font-medium">
                  {t("pay.total")}
                </th>
              </tr>
            </thead>
            <tbody>
              {(invoice.line_items ?? []).map((it, i) => (
                // biome-ignore lint/suspicious/noArrayIndexKey: lines have no id and never reorder here
                <tr key={i} className="border-t border-border/60">
                  <td className="px-3 py-2">
                    <p>{it.description || "—"}</p>
                    <p className="text-xs text-muted-foreground">
                      {it.quantity.toLocaleString(language)} ×{" "}
                      {euro(it.unit_price_cents)}
                    </p>
                  </td>
                  <td className="px-3 py-2 text-right font-mono tabular-nums">
                    {euro(it.total_cents)}
                  </td>
                </tr>
              ))}
            </tbody>
            <tfoot className="border-t border-border/70 text-xs">
              <tr>
                <td className="px-3 pt-2 text-muted-foreground">
                  {t("pay.subtotal")}
                </td>
                <td className="px-3 pt-2 text-right font-mono tabular-nums">
                  {euro(invoice.subtotal_cents)}
                </td>
              </tr>
              <tr>
                <td className="px-3 text-muted-foreground">
                  {t("pay.vat", { rate: invoice.vat_rate ?? 0 })}
                </td>
                <td className="px-3 text-right font-mono tabular-nums">
                  {euro(invoice.vat_amount_cents)}
                </td>
              </tr>
              <tr className="text-sm font-bold">
                <td className="px-3 pb-2 pt-1">{t("pay.total")}</td>
                <td className="px-3 pb-2 pt-1 text-right font-mono tabular-nums">
                  {euro(invoice.total_cents)}
                </td>
              </tr>
            </tfoot>
          </table>
        </div>
      </section>

      <a
        href={publicInvoiceApi.pdfUrl(token, language)}
        className={cn(buttonVariants(), "mt-5 w-full rounded-full sm:w-auto")}
      >
        <Download className="mr-1.5 size-4" />
        {t("pay.downloadPdf")}
      </a>

      {/* Registration details, as on the PDF */}
      <footer className="mt-8 border-t border-border/60 pt-4 text-[11px] text-muted-foreground">
        {[
          company.kvk_number && `KvK ${company.kvk_number}`,
          company.vat_number && `${t("pay.vatNumber")} ${company.vat_number}`,
          company.email,
          company.phone,
        ]
          .filter(Boolean)
          .join(" · ")}
      </footer>
    </Shell>
  );
}

function Shell({ children }) {
  return (
    <main className="min-h-screen bg-background px-4 py-8 sm:py-14">
      <div className="mx-auto w-full max-w-xl rounded-2xl border border-border/70 bg-card p-5 shadow-sm sm:p-8">
        {children}
      </div>
    </main>
  );
}

function CopyRow({ label, value, t, mono = false }) {
  const [copied, setCopied] = useState(false);
  if (!value) return null;
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 1_500);
    } catch {
      // Copying isn't allowed here; the value is still on screen to select
    }
  };
  return (
    <div className="flex items-center justify-between gap-3">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="flex min-w-0 items-center gap-1.5">
        <span
          className={cn(
            "truncate text-sm font-medium",
            mono && "font-mono tracking-tight",
          )}
        >
          {value}
        </span>
        <button
          type="button"
          onClick={copy}
          className="flex size-7 shrink-0 items-center justify-center rounded-lg text-muted-foreground transition-all hover:bg-muted hover:text-foreground active:scale-90"
          aria-label={t("pay.copy", { label })}
          title={t("pay.copy", { label })}
        >
          {copied ? (
            <Check className="size-3.5 text-emerald-600" />
          ) : (
            <Copy className="size-3.5" />
          )}
        </button>
      </dd>
    </div>
  );
}
