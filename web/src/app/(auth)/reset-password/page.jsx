"use client";

import {
  AlertCircle,
  CheckCircle2,
  Eye,
  EyeOff,
  Loader2,
  Lock,
  LockKeyhole,
  XCircle,
} from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { authApi } from "@/lib/api/auth";
import { useAuth } from "@/lib/auth/AuthContext";
import { useT } from "@/lib/preferences/PreferencesContext";
import { cn } from "@/lib/utils";
import { AUTH_MESSAGE_VARS, validateNewPassword } from "@/schemas/authSchema";

/**
 * Opened from the link in the "Wachtwoord vergeten" email: /reset-password?token=...
 */
export default function ResetPasswordPage() {
  return (
    <Suspense
      fallback={
        <div className="flex justify-center py-6">
          <Loader2 className="size-7 animate-spin text-muted-foreground" />
        </div>
      }
    >
      <ResetPassword />
    </Suspense>
  );
}

function Outcome({ ok, title, text, href, linkText }) {
  return (
    <div className="flex flex-col items-center gap-3 py-2 text-center">
      {ok ? (
        <CheckCircle2 className="size-9 text-emerald-500" />
      ) : (
        <XCircle className="size-9 text-destructive" />
      )}
      <h1 className="text-base font-bold text-foreground">{title}</h1>
      <p className="text-xs text-muted-foreground">{text}</p>
      <Link
        href={href}
        className={cn(buttonVariants({ size: "sm" }), "mt-2 rounded-xl")}
      >
        {linkText}
      </Link>
    </div>
  );
}

function ResetPassword() {
  const t = useT();
  const token = useSearchParams().get("token");
  const { isAuthenticated, logout } = useAuth();
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [fieldErrors, setFieldErrors] = useState({});
  const [serverError, setServerError] = useState("");
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [status, setStatus] = useState(token ? "form" : "missing");

  const handleSubmit = async (e) => {
    e.preventDefault();
    setServerError("");
    const validation = validateNewPassword({ password, confirmPassword });
    if (!validation.isValid) {
      setFieldErrors(validation.errors);
      return;
    }
    setFieldErrors({});
    setIsSubmitting(true);
    try {
      await authApi.resetPassword({ token, password });
      // Every session was logged out on the server, this one included
      if (isAuthenticated) await logout();
      setStatus("success");
    } catch (err) {
      if (err?.status === 400) {
        setStatus("invalid");
      } else if (err?.status === 422) {
        setFieldErrors({ password: "auth.validation.passwordTooShort" });
      } else {
        setServerError(
          err?.isRateLimit ? err.message : t("resetPassword.failed"),
        );
      }
    } finally {
      setIsSubmitting(false);
    }
  };

  if (status === "success") {
    return (
      <Outcome
        ok
        title={t("resetPassword.successTitle")}
        text={t("resetPassword.successText")}
        href="/login"
        linkText={t("resetPassword.toLogin")}
      />
    );
  }
  if (status !== "form") {
    return (
      <Outcome
        title={t("resetPassword.invalidTitle")}
        text={
          status === "missing"
            ? t("resetPassword.missingToken")
            : t("resetPassword.invalidText")
        }
        href="/forgot-password"
        linkText={t("resetPassword.requestNew")}
      />
    );
  }

  const passwordInput = (id, value, setValue, field, autoFocus) => (
    <div className="relative">
      <Lock className="absolute left-3 top-1/2 -translate-y-1/2 size-4 text-muted-foreground" />
      <Input
        id={id}
        type={showPassword ? "text" : "password"}
        placeholder={t("auth.newPasswordPlaceholder", AUTH_MESSAGE_VARS)}
        value={value}
        onChange={(e) => {
          setValue(e.target.value);
          if (fieldErrors[field]) {
            setFieldErrors((prev) => ({ ...prev, [field]: undefined }));
          }
        }}
        disabled={isSubmitting}
        className="pl-9.5 pr-10"
        autoComplete="new-password"
        autoFocus={autoFocus}
        required
      />
      <button
        type="button"
        onClick={() => setShowPassword(!showPassword)}
        className="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground cursor-pointer"
        title={showPassword ? t("auth.hidePassword") : t("auth.showPassword")}
      >
        {showPassword ? (
          <EyeOff className="size-4" />
        ) : (
          <Eye className="size-4" />
        )}
      </button>
    </div>
  );

  return (
    <div className="space-y-6">
      <div className="space-y-1.5 text-center">
        <div className="inline-flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary border border-primary/20 mb-2">
          <LockKeyhole className="size-5" />
        </div>
        <h1 className="text-xl font-bold tracking-tight text-foreground">
          {t("resetPassword.title")}
        </h1>
        <p className="text-xs text-muted-foreground">
          {t("resetPassword.subtitle")}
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
            htmlFor="reset-password"
            className="text-xs font-semibold text-foreground"
          >
            {t("resetPassword.newPassword")}
          </label>
          {passwordInput(
            "reset-password",
            password,
            setPassword,
            "password",
            true,
          )}
          {fieldErrors.password && (
            <p className="text-[11px] text-destructive">
              {t(fieldErrors.password, AUTH_MESSAGE_VARS)}
            </p>
          )}
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="reset-password-confirm"
            className="text-xs font-semibold text-foreground"
          >
            {t("auth.confirmPassword")}
          </label>
          {passwordInput(
            "reset-password-confirm",
            confirmPassword,
            setConfirmPassword,
            "confirmPassword",
            false,
          )}
          {fieldErrors.confirmPassword && (
            <p className="text-[11px] text-destructive">
              {t(fieldErrors.confirmPassword, AUTH_MESSAGE_VARS)}
            </p>
          )}
        </div>

        <Button
          type="submit"
          disabled={isSubmitting}
          className="w-full h-10 rounded-xl font-semibold shadow-xs cursor-pointer"
        >
          {isSubmitting ? t("resetPassword.saving") : t("resetPassword.save")}
        </Button>
      </form>
    </div>
  );
}
