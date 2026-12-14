"use client";

import {
  AlertCircle,
  ArrowRight,
  KeyRound,
  Mail,
  MailCheck,
} from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { authApi } from "@/lib/api/auth";
import { useT } from "@/lib/preferences/PreferencesContext";
import {
  AUTH_MESSAGE_VARS,
  validateForgotPassword,
} from "@/schemas/authSchema";

/**
 * "Wachtwoord vergeten": asks for a reset link by email. The answer is the
 * same whether or not the address has an account.
 */
export default function ForgotPasswordPage() {
  const t = useT();
  const [email, setEmail] = useState("");
  const [fieldError, setFieldError] = useState(null);
  const [serverError, setServerError] = useState("");
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [sentTo, setSentTo] = useState(null);

  const handleSubmit = async (e) => {
    e.preventDefault();
    setServerError("");
    const validation = validateForgotPassword({ email });
    if (!validation.isValid) {
      setFieldError(validation.errors.email);
      return;
    }
    setFieldError(null);
    setIsSubmitting(true);
    try {
      await authApi.forgotPassword(email);
      setSentTo(email.trim());
    } catch (err) {
      setServerError(
        err?.isRateLimit ? err.message : t("forgotPassword.failed"),
      );
    } finally {
      setIsSubmitting(false);
    }
  };

  if (sentTo) {
    return (
      <div className="flex flex-col items-center gap-3 py-2 text-center">
        <MailCheck className="size-9 text-emerald-500" />
        <h1 className="text-base font-bold text-foreground">
          {t("forgotPassword.sentTitle")}
        </h1>
        <p className="text-xs text-muted-foreground">
          {t("forgotPassword.sentText", { email: sentTo })}
        </p>
        <div className="flex flex-col items-center gap-2 pt-2">
          <Link
            href="/login"
            className="text-xs font-semibold text-primary hover:underline"
          >
            {t("forgotPassword.backToLogin")}
          </Link>
          <button
            type="button"
            onClick={() => setSentTo(null)}
            className="text-xs text-muted-foreground hover:text-foreground cursor-pointer"
          >
            {t("forgotPassword.tryAgain")}
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="space-y-1.5 text-center">
        <div className="inline-flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary border border-primary/20 mb-2">
          <KeyRound className="size-5" />
        </div>
        <h1 className="text-xl font-bold tracking-tight text-foreground">
          {t("forgotPassword.title")}
        </h1>
        <p className="text-xs text-muted-foreground">
          {t("forgotPassword.subtitle")}
        </p>
      </div>

      {serverError && (
        <div className="flex items-start gap-2.5 p-3 rounded-xl bg-destructive/10 border border-destructive/20 text-destructive text-xs font-medium animate-in fade-in">
          <AlertCircle className="size-4 shrink-0 mt-0.5" />
          <p className="flex-1">{serverError}</p>
        </div>
      )}

      <form onSubmit={handleSubmit} className="space-y-4" noValidate>
        <div className="space-y-1.5">
          <label
            htmlFor="forgot-email"
            className="text-xs font-semibold text-foreground flex items-center justify-between"
          >
            <span>{t("auth.email")}</span>
            {fieldError && (
              <span className="text-[11px] text-destructive font-normal">
                {t(fieldError, AUTH_MESSAGE_VARS)}
              </span>
            )}
          </label>
          <div className="relative">
            <Mail className="absolute left-3 top-1/2 -translate-y-1/2 size-4 text-muted-foreground" />
            <Input
              id="forgot-email"
              type="email"
              placeholder={t("auth.emailPlaceholder")}
              value={email}
              onChange={(e) => {
                setEmail(e.target.value);
                setFieldError(null);
              }}
              disabled={isSubmitting}
              className="pl-9.5"
              autoComplete="email"
              autoFocus
              required
            />
          </div>
        </div>

        <Button
          type="submit"
          disabled={isSubmitting}
          className="w-full h-10 rounded-xl font-semibold gap-2 shadow-xs cursor-pointer"
        >
          {isSubmitting ? (
            t("forgotPassword.sending")
          ) : (
            <>
              <span>{t("forgotPassword.send")}</span>
              <ArrowRight className="size-4" />
            </>
          )}
        </Button>
      </form>

      <div className="pt-4 border-t border-border/50 text-center text-xs">
        <Link
          href="/login"
          className="font-semibold text-primary hover:underline"
        >
          {t("forgotPassword.backToLogin")}
        </Link>
      </div>
    </div>
  );
}
