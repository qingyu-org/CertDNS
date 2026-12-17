import { ClientResponseError } from "pocketbase";

import {
  type DnsAccount,
  type DnsAuditLog,
  type DnsDiscoveryResult,
  type DnsMaintenanceResult,
  type DnsNotificationAccount,
  type DnsProviderCapabilities,
  type DnsRecord,
  type DnsRecordBatchResult,
  type DnsRecordInput,
  type DnsRelatedCertificate,
  type DnsSettings,
  type DnsSummary,
  type DnsSyncWarning,
  type DnsZone,
  type DnsZoneBatchResult,
  type DnsZoneCapabilities,
  type PageResult,
} from "@/domain/dns";

import { getPocketBase } from "../repository/_pocketbase";

const pb = getPocketBase();

const API_BASE = "/api/dns/v1";

interface ApiErrorBody {
  key?: string;
  message?: string;
  fields?: Record<string, string>;
  details?: Record<string, unknown>;
  retryable?: boolean;
  requestId?: string;
}

interface ApiEnvelope<T> {
  code: number;
  msg: string;
  data: T;
  error?: ApiErrorBody;
}

export class DnsApiError extends Error {
  readonly key: string;
  readonly status: number;
  readonly fields: Record<string, string>;
  readonly details: Record<string, unknown>;
  readonly retryable: boolean;
  readonly requestId: string;

  constructor(options: {
    key: string;
    message: string;
    status: number;
    fields?: Record<string, string>;
    details?: Record<string, unknown>;
    retryable?: boolean;
    requestId?: string;
  }) {
    super(options.message);
    this.name = "DnsApiError";
    this.key = options.key;
    this.status = options.status;
    this.fields = options.fields ?? {};
    this.details = options.details ?? {};
    this.retryable = options.retryable ?? false;
    this.requestId = options.requestId ?? "";
  }
}

export const isDnsApiError = (err: unknown): err is DnsApiError => {
  return err instanceof DnsApiError;
};

export const getDnsErrorMessage = (err: unknown): string => {
  if (err instanceof DnsApiError) {
    return err.message || err.key;
  }
  if (err instanceof Error) {
    return err.message;
  }
  if (typeof err === "string") {
    return err;
  }
  return "Unknown error";
};

type QueryValue = string | number | boolean | undefined | null;

const buildQuery = (params?: Record<string, QueryValue>): string => {
  if (!params) return "";
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === "") continue;
    search.set(key, String(value));
  }
  const raw = search.toString();
  return raw ? `?${raw}` : "";
};

async function request<T>(method: "GET" | "POST" | "PATCH" | "DELETE", path: string, payload?: unknown): Promise<T> {
  try {
    const options: { method: string; body?: unknown; headers?: Record<string, string>; requestKey: null } = { method, requestKey: null };
    if (payload !== undefined) {
      options.body = payload;
    }
    const resp = await pb.send<ApiEnvelope<T>>(`${API_BASE}${path}`, options);
    if (resp.code !== 0) {
      throw new DnsApiError({
        key: resp.error?.key ?? "DNS_REQUEST_FAILED",
        message: resp.error?.message ?? resp.msg ?? "Request failed",
        status: resp.code || 500,
        fields: resp.error?.fields,
        details: resp.error?.details,
        retryable: resp.error?.retryable,
        requestId: resp.error?.requestId,
      });
    }
    return resp.data;
  } catch (err) {
    if (err instanceof DnsApiError) {
      throw err;
    }
    if (err instanceof ClientResponseError) {
      if (err.isAbort) {
        throw err;
      }
      const body = (typeof err.response === "object" && err.response !== null ? err.response : {}) as Partial<ApiEnvelope<T>>;
      const errorBody = body.error ?? {};
      throw new DnsApiError({
        key: errorBody.key ?? `DNS_HTTP_${err.status}`,
        message: errorBody.message ?? body.msg ?? err.message ?? "Request failed",
        status: err.status || 500,
        fields: errorBody.fields,
        details: errorBody.details,
        retryable: errorBody.retryable,
        requestId: errorBody.requestId ?? err.response?.headers?.["x-request-id"],
      });
    }
    throw err;
  }
}

// #region metadata

export const getProviders = async (): Promise<DnsProviderCapabilities[]> => {
  const res = await request<{ providers: DnsProviderCapabilities[] }>("GET", "/providers");
  return res.providers ?? [];
};

export const getAccounts = async (): Promise<DnsAccount[]> => {
  const res = await request<{ accounts: DnsAccount[] }>("GET", "/accounts");
  return res.accounts ?? [];
};

export const getNotificationAccounts = async (): Promise<DnsNotificationAccount[]> => {
  const res = await request<{ accounts: DnsNotificationAccount[] }>("GET", "/notification-accounts");
  return res.accounts ?? [];
};

export const getSummary = (): Promise<DnsSummary> => request<DnsSummary>("GET", "/summary");

export const getSettings = (): Promise<DnsSettings> => request<DnsSettings>("GET", "/settings");

export const updateSettings = (payload: Partial<Pick<DnsSettings, "reminderEnabled" | "thresholdDays" | "notificationAccessIds">>): Promise<DnsSettings> => {
  return request<DnsSettings>("PATCH", "/settings", payload);
};

// #endregion

// #region zones

export interface ListZonesParams {
  keyword?: string;
  accountId?: string;
  providerKey?: string;
  state?: string;
  expiry?: string;
  page?: number;
  perPage?: number;
  sortBy?: string;
  sortOrder?: "asc" | "desc";
}

export const listZones = (params?: ListZonesParams): Promise<PageResult<DnsZone>> => {
  return request<PageResult<DnsZone>>("GET", `/zones${buildQuery(params as Record<string, QueryValue>)}`);
};

export const getZone = (zoneId: string): Promise<DnsZone> => {
  return request<DnsZone>("GET", `/zones/${encodeURIComponent(zoneId)}`);
};

export interface UpdateZonePayload {
  expectedVersion?: number;
  reminderEnabled?: boolean;
  reminderDays?: number;
  remark?: string;
  registration?: {
    registeredAt?: string | null;
    expiresAt?: string | null;
    locked?: boolean;
    clear?: boolean;
  };
  refreshRdap?: boolean;
}

export const updateZone = (zoneId: string, payload: UpdateZonePayload): Promise<DnsZone> => {
  return request<DnsZone>("PATCH", `/zones/${encodeURIComponent(zoneId)}`, payload);
};

export const refreshZoneRDAP = (zoneId: string): Promise<DnsZone> => {
  return request<DnsZone>("POST", `/zones/${encodeURIComponent(zoneId)}/refresh-rdap`);
};

export const syncZone = (zoneId: string): Promise<DnsZoneBatchResult> => {
  return request<DnsZoneBatchResult>("POST", `/zones/${encodeURIComponent(zoneId)}/sync`);
};

export const syncZones = (zoneIds: string[]): Promise<DnsZoneBatchResult> => {
  return request<DnsZoneBatchResult>("POST", "/zones/sync", { zoneIds });
};

export const discoverZones = (accessId: string): Promise<DnsDiscoveryResult> => {
  return request<DnsDiscoveryResult>("POST", "/discover", { accessId });
};

export const manageZones = (accessId: string, zones: Array<{ externalId?: string; name: string }>): Promise<DnsZoneBatchResult> => {
  return request<DnsZoneBatchResult>("POST", "/zones/manage", { accessId, zones });
};

export const unmanageZones = (zoneIds: string[]): Promise<DnsZoneBatchResult> => {
  return request<DnsZoneBatchResult>("POST", "/zones/unmanage", { zoneIds });
};

export const getZoneCapabilities = (zoneId: string): Promise<DnsZoneCapabilities> => {
  return request<DnsZoneCapabilities>("GET", `/zones/${encodeURIComponent(zoneId)}/capabilities`);
};

export const getZoneCertificates = async (zoneId: string): Promise<DnsRelatedCertificate[]> => {
  const res = await request<{ certificates: DnsRelatedCertificate[] }>("GET", `/zones/${encodeURIComponent(zoneId)}/certificates`);
  return res.certificates ?? [];
};

export const runMaintenance = (): Promise<DnsMaintenanceResult> => {
  return request<DnsMaintenanceResult>("POST", "/maintenance/run");
};

// #endregion

// #region records

export interface ListRecordsParams {
  keyword?: string;
  type?: string;
  lineId?: string;
  status?: string;
  readOnly?: string;
  page?: number;
  perPage?: number;
  sortBy?: string;
  sortOrder?: "asc" | "desc";
}

export const listRecords = (zoneId: string, params?: ListRecordsParams): Promise<PageResult<DnsRecord>> => {
  return request<PageResult<DnsRecord>>("GET", `/zones/${encodeURIComponent(zoneId)}/records${buildQuery(params as Record<string, QueryValue>)}`);
};

export const createRecord = (zoneId: string, input: DnsRecordInput): Promise<DnsRecord> => {
  return request<DnsRecord>("POST", `/zones/${encodeURIComponent(zoneId)}/records`, input);
};

export const updateRecord = (
  zoneId: string,
  recordId: string,
  payload: { expectedFingerprint?: string; expectedVersion?: number; input: DnsRecordInput }
): Promise<DnsRecord> => {
  return request<DnsRecord>("PATCH", `/zones/${encodeURIComponent(zoneId)}/records/${encodeURIComponent(recordId)}`, payload);
};

export const deleteRecord = (
  zoneId: string,
  recordId: string,
  expectedFingerprint?: string
): Promise<{ deleted: boolean; syncWarning?: DnsSyncWarning | null }> => {
  return request<{ deleted: boolean; syncWarning?: DnsSyncWarning | null }>(
    "DELETE",
    `/zones/${encodeURIComponent(zoneId)}/records/${encodeURIComponent(recordId)}`,
    {
      expectedFingerprint,
    }
  );
};

export const setRecordState = (zoneId: string, recordId: string, enabled: boolean, expectedFingerprint?: string): Promise<DnsRecord> => {
  return request<DnsRecord>("POST", `/zones/${encodeURIComponent(zoneId)}/records/${encodeURIComponent(recordId)}/state`, {
    enabled,
    expectedFingerprint,
  });
};

export type DnsRecordBatchOperation = "delete" | "enable" | "disable" | "set_ttl";

export const batchRecords = (
  zoneId: string,
  payload: {
    operation: DnsRecordBatchOperation;
    targets: Array<{ recordId: string; expectedFingerprint?: string }>;
    ttl?: number | null;
  }
): Promise<DnsRecordBatchResult> => {
  return request<DnsRecordBatchResult>("POST", `/zones/${encodeURIComponent(zoneId)}/record-batches`, payload);
};

// #endregion

// #region audit

export interface ListAuditParams {
  zoneId?: string;
  action?: string;
  result?: string;
  keyword?: string;
  from?: string;
  to?: string;
  page?: number;
  perPage?: number;
}

export const listAudit = (params?: ListAuditParams): Promise<PageResult<DnsAuditLog>> => {
  return request<PageResult<DnsAuditLog>>("GET", `/audit${buildQuery(params as Record<string, QueryValue>)}`);
};

export const listZoneAudit = (zoneId: string, params?: Omit<ListAuditParams, "zoneId">): Promise<PageResult<DnsAuditLog>> => {
  return request<PageResult<DnsAuditLog>>("GET", `/zones/${encodeURIComponent(zoneId)}/audit${buildQuery(params as Record<string, QueryValue>)}`);
};

// #endregion
