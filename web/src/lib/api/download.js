import { currentLanguage, translate } from "@/lib/i18n/dictionaries";
import { tokenStorage } from "./auth";
import { ApiClientError, getApiBaseUrl, notifyUnauthorized } from "./client";

/**
 * Reads the file name from a Content-Disposition header.
 * Prefers the UTF-8 `filename*` form, falls back to `filename`.
 * @param {string | null} header
 */
export function filenameFromDisposition(header) {
  if (!header) return null;
  const encoded = header.match(/filename\*\s*=\s*UTF-8''([^;]+)/i);
  if (encoded) {
    try {
      return decodeURIComponent(encoded[1].trim());
    } catch {
      // fall through to the plain filename
    }
  }
  const plain = header.match(/filename\s*=\s*"?([^";]+)"?/i);
  return plain ? plain[1].trim() : null;
}

/** Hands a blob to the browser as a download (it lands in the Downloads folder) */
export function saveBlob(blob, filename) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  link.remove();
  // Give the browser a moment to start the download before freeing the blob
  setTimeout(() => URL.revokeObjectURL(url), 1_000);
}

/**
 * Fetches a file from the API (logged in) and saves it to the user's downloads.
 * @param {string} endpoint path including query, e.g. "/api/v1/invoices/inv_1/pdf"
 * @param {string} fallbackName used when the server sends no file name
 * @returns {Promise<{ filename: string }>}
 */
export async function downloadFile(endpoint, fallbackName) {
  const token = tokenStorage.getToken();
  let response;
  try {
    response = await fetch(`${getApiBaseUrl()}${endpoint}`, {
      method: "GET",
      credentials: "include",
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
  } catch {
    throw new ApiClientError(translate(currentLanguage(), "errors.network"), 0);
  }

  if (!response.ok) {
    if (response.status === 401) notifyUnauthorized();
    const data = await response.json().catch(() => null);
    throw new ApiClientError(
      data?.error ||
        data?.message ||
        translate(currentLanguage(), "errors.requestFailed", {
          status: response.status,
        }),
      response.status,
      data,
    );
  }

  const blob = await response.blob();
  const filename =
    filenameFromDisposition(response.headers.get("content-disposition")) ||
    fallbackName;
  saveBlob(blob, filename);
  return { filename };
}
