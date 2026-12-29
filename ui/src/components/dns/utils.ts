import dayjs from "dayjs";

import { DnsApiError } from "@/api/dns";
import { DNS_EXPIRY_STATES, type DnsLine, type DnsRegistrationInfo, type DnsSyncWarning } from "@/domain/dns";
import { unwrapErrMsg } from "@/utils/error";

export const expiryStateColor = (state?: string | null): string => {
  switch (state) {
    case DNS_EXPIRY_STATES.EXPIRED:
      return "error";
    case DNS_EXPIRY_STATES.WITHIN_7D:
      return "warning";
    case DNS_EXPIRY_STATES.WITHIN_30D:
      return "processing";
    case DNS_EXPIRY_STATES.OK:
      return "success";
    default:
      return "default";
  }
};

export const expiryStateLabelKey = (state?: string | null): string => {
  switch (state) {
    case DNS_EXPIRY_STATES.EXPIRED:
      return "dns.expiry.expired";
    case DNS_EXPIRY_STATES.WITHIN_7D:
      return "dns.expiry.within_7d";
    case DNS_EXPIRY_STATES.WITHIN_30D:
      return "dns.expiry.within_30d";
    case DNS_EXPIRY_STATES.OK:
      return "dns.expiry.ok";
    default:
      return "dns.expiry.unknown";
  }
};

export const expiryStateDotClass = (state?: string | null): string => {
  switch (state) {
    case DNS_EXPIRY_STATES.EXPIRED:
      return "bg-error";
    case DNS_EXPIRY_STATES.WITHIN_7D:
      return "bg-warning";
    case DNS_EXPIRY_STATES.WITHIN_30D:
      return "bg-info";
    case DNS_EXPIRY_STATES.OK:
      return "bg-success";
    default:
      return "bg-gray-400";
  }
};

export const zoneSyncColor = (state?: string | null): "error" | "warning" | "success" => {
  if (state === "sync_error") return "error";
  if (state === "sync_warning") return "warning";
  return "success";
};

export const zoneSyncLabelKey = (state?: string | null): string => {
  if (state === "sync_error") return "dns.sync.error";
  if (state === "sync_warning") return "dns.sync.warning";
  return "dns.sync.ok";
};

export const zoneSyncErrorTextKey = (state?: string | null): string => {
  return state === "sync_warning" ? "dns.sync.warning_with_key" : "dns.sync.error_with_key";
};

export const formatDateTime = (value?: string | null): string => {
  if (!value) return "—";
  const d = dayjs(value);
  return d.isValid() ? d.format("YYYY-MM-DD HH:mm:ss") : "—";
};

export const formatDate = (value?: string | null): string => {
  if (!value) return "—";
  const d = dayjs(value);
  return d.isValid() ? d.format("YYYY-MM-DD") : "—";
};

export const daysRemainingText = (
  t: (key: string, options?: Record<string, unknown>) => string,
  registration: DnsRegistrationInfo,
  expiryState?: string | null
): string => {
  if (!registration.expiresAt) {
    return t("dns.expiry.no_expiry");
  }
  if (expiryState === DNS_EXPIRY_STATES.EXPIRED) {
    const expiredDays = dayjs().startOf("day").diff(dayjs(registration.expiresAt).startOf("day"), "day");
    if (expiredDays <= 0) {
      return t("dns.expiry.expired_today");
    }
    return t("dns.expiry.expired_days", { num: expiredDays });
  }
  const leftDays = dayjs(registration.expiresAt).startOf("day").diff(dayjs().startOf("day"), "day");
  if (leftDays <= 0) {
    return t("dns.expiry.today");
  }
  return t("dns.expiry.left_days", { num: leftDays });
};

export const resolveLineName = (lineId: string | undefined, lineName: string | undefined, lines: DnsLine[] = []): string => {
  const id = (lineId ?? "").trim();
  const name = (lineName ?? "").trim();
  if (id) {
    const matched = lines.find((line) => line.id === id)?.name?.trim();
    if (matched && matched !== id) return matched;
  }
  if (name && name !== id) return name;
  return id || name || "—";
};

export const syncWarningMessage = (t: (key: string, options?: Record<string, unknown>) => string, warning?: DnsSyncWarning | null): string => {
  if (!warning) return "";
  return t(warning.retryable ? "dns.records.sync_pending" : "dns.records.sync_pending_manual", { message: warning.message });
};

/** Maps known DNS API error keys to localized messages, falling back to the server message. */
export const dnsErrorMessage = (err: unknown, t: (key: string) => string): string => {
  if (err instanceof DnsApiError && err.key === "DNS_RDAP_UNAVAILABLE_DENIC") {
    return t("dns.info.registration.denic_refresh_failed");
  }
  return unwrapErrMsg(err);
};
