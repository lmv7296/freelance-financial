import { tokenStorage } from "./auth";
import { apiRequest } from "./client";
import { downloadFile } from "./download";

/**
 * Reports API
 * The backend builds the report from the user's invoices and expenses and returns the file.
 * See docs/reports-backend.md and src/types/reports.d.ts for the contract.
 */
export const reportsApi = {
  /**
   * Which reports and formats the backend supports, and which years have data
   * @returns {Promise<import("@/types/reports").ReportOptions>}
   */
  getOptions: async () => {
    const data = await apiRequest("/api/v1/reports/options", {
      method: "GET",
      token: tokenStorage.getToken() || undefined,
    });
    // Go sends unset slices as null
    return {
      reports: Array.isArray(data?.reports)
        ? data.reports.map((r) => ({
            ...r,
            formats: Array.isArray(r.formats) ? r.formats : [],
          }))
        : [],
      available_years: Array.isArray(data?.available_years)
        ? data.available_years
        : [],
    };
  },

  /**
   * Generates a report and saves it to the user's downloads
   * @param {import("@/types/reports").ReportKey} key
   * @param {import("@/types/reports").ReportRequest} request
   * @returns {Promise<{ filename: string }>}
   */
  download: async (key, { format, from, to, lang }) => {
    const query = new URLSearchParams({ format, from, to, lang });
    return downloadFile(
      `/api/v1/reports/${encodeURIComponent(key)}?${query}`,
      `${key}_${from}_${to}.${format}`,
    );
  },
};
