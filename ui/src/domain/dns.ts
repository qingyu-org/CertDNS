import { ACCESS_PROVIDERS } from "./provider";

export interface DnsLine {
  id: string;
  name: string;
  parent?: string | null;
}

export interface DnsProviderCapabilities {
  providerKey: string;
  accessProvider: string;
  displayName: string;
  description: string;
  recordTypes: string[];
  writableRecordTypes: string[];
  supportsAutoTtl: boolean;
  minTtl: number;
  maxTtl: number;
  defaultTtl: number;
  supportsNativeToggle: boolean;
  supportsProxied: boolean;
  supportsLine: boolean;
  supportsWeight: boolean;
  supportsRemark: boolean;
  supportsPort: boolean;
  priorityTypes: string[];
  proxyTypes: string[];
  defaultLineId: string;
  lines?: DnsLine[];
}

export interface DnsAccount {
  id: string;
  accessId: string;
  accessName: string;
  accessProvider: string;
  providerKey: string;
  providerName: string;
  enabled: boolean;
  managedZoneCount: number;
  lastDiscoveryAt?: ISO8601String | null;
  lastSyncAt?: ISO8601String | null;
  lastErrorKey: string;
  createdAt: ISO8601String;
  updatedAt: ISO8601String;
  capabilities?: DnsProviderCapabilities;
  accessConfigured?: boolean;
  accessDeleted?: boolean;
  accessReserved?: string;
}

export interface DnsDiscoveryZone {
  externalId: string;
  name: string;
  managed: boolean;
  zoneId?: string;
  state?: string;
  nameservers?: string[];
  recordCount?: number;
}

export interface DnsDiscoveryResult {
  accessId: string;
  providerKey: string;
  providerName: string;
  zones: DnsDiscoveryZone[];
  fetchedAt: ISO8601String;
}

export interface DnsRegistrationInfo {
  registeredAt?: ISO8601String | null;
  expiresAt?: ISO8601String | null;
  source: "unknown" | "rdap" | "whois" | "manual" | string;
  checkedAt?: ISO8601String | null;
  locked: boolean;
}

export const DNS_EXPIRY_STATES = Object.freeze({
  UNKNOWN: "unknown",
  OK: "ok",
  WITHIN_30D: "within_30d",
  WITHIN_7D: "within_7d",
  EXPIRED: "expired",
} as const);

export type DnsExpiryState = (typeof DNS_EXPIRY_STATES)[keyof typeof DNS_EXPIRY_STATES];

export interface DnsZone {
  id: string;
  accountId: string;
  accessId: string;
  accessName: string;
  accessProvider: string;
  accessDeleted: boolean;
  providerKey: string;
  providerName: string;
  externalId: string;
  name: string;
  state: "active" | "sync_warning" | "sync_error" | string;
  recordCount: number;
  snapshotVersion: number;
  lastSyncAt?: ISO8601String | null;
  lastErrorKey: string;
  nameservers: string[];
  remoteCreatedAt?: ISO8601String | null;
  registration: DnsRegistrationInfo;
  reminderEnabled: boolean;
  reminderDays: number;
  remark: string;
  managedAt: ISO8601String;
  version: number;
  createdAt: ISO8601String;
  updatedAt: ISO8601String;
  expiryState: DnsExpiryState | string;
  daysRemaining?: number | null;
}

export interface DnsSyncWarning {
  key: string;
  message: string;
  retryable?: boolean;
}

export interface DnsRecord {
  id: string;
  zoneId: string;
  externalId: string;
  name: string;
  fqdn: string;
  type: string;
  value: string;
  ttl: number;
  priority?: number | null;
  weight?: number | null;
  port?: number | null;
  lineId: string;
  lineName: string;
  enabled: boolean;
  proxied?: boolean | null;
  proxiable: boolean;
  remark: string;
  readOnly: boolean;
  readOnlyReason: string;
  fingerprint: string;
  version: number;
  observedAt: ISO8601String;
  syncWarning?: DnsSyncWarning | null;
}

export interface DnsRecordInput {
  name: string;
  type: string;
  value: string;
  ttl?: number | null;
  priority?: number | null;
  weight?: number | null;
  port?: number | null;
  lineId?: string;
  proxied?: boolean | null;
  remark?: string;
}

export interface DnsRecordBatchItemResult {
  recordId: string;
  name: string;
  type: string;
  value: string;
  success: boolean;
  errorKey?: string;
  message?: string;
}

export interface DnsRecordBatchResult {
  operation: string;
  succeeded: number;
  failed: number;
  items: DnsRecordBatchItemResult[];
  syncWarning?: DnsSyncWarning | null;
}

export interface DnsZoneBatchItemResult {
  zoneId: string;
  name: string;
  success: boolean;
  errorKey?: string;
  message?: string;
  retryable?: boolean;
}

export interface DnsZoneBatchResult {
  operation: string;
  succeeded: number;
  failed: number;
  items: DnsZoneBatchItemResult[];
}

export interface DnsAuditLog {
  id: string;
  occurredAt: ISO8601String;
  actorType: string;
  actorId: string;
  actorLabel: string;
  action: string;
  source: string;
  accountId: string;
  zoneId: string;
  zoneName: string;
  recordId: string;
  recordName: string;
  recordType: string;
  recordValue: string;
  result: "success" | "failure" | string;
  errorKey: string;
  errorMessage: string;
  detail: string;
  requestId: string;
}

export interface DnsSettings {
  reminderEnabled: boolean;
  thresholdDays: number[];
  notificationAccessIds: string[];
  version: number;
}

export interface DnsSummary {
  managedZones: number;
  totalRecords: number;
  expired: number;
  within7Days: number;
  within30Days: number;
  expiryUnknown: number;
  syncErrors: number;
  syncWarnings?: number;
  accounts: number;
}

export interface DnsNotificationAccount {
  id: string;
  name: string;
  provider: string;
}

export interface DnsZoneCapabilities {
  capabilities: DnsProviderCapabilities;
  lines: DnsLine[];
}

export interface DnsRelatedCertificate {
  id: string;
  subjectName: string;
  subjectAltNames: string[];
  issuerName: string;
  validityNotAfter?: ISO8601String | null;
  isRevoked: boolean;
  workflowId: string;
  matchedNames: string[];
}

export interface PageResult<T> {
  items: T[];
  page: number;
  perPage: number;
  totalItems: number;
  totalPages: number;
}

export interface DnsReminderRunResult {
  checked: number;
  sent: number;
  failed: number;
  skipped: number;
  finishedAt: string;
}

export interface DnsMaintenanceResult {
  rdapChecked: number;
  rdapUpdated: number;
  rdapFailed: number;
  syncZones: number;
  syncFailed: number;
  reminders: DnsReminderRunResult;
  finishedAt: ISO8601String;
}

// Access providers whose credentials can manage DNS zones in CertDNS.
export const DNS_MANAGED_ACCESS_PROVIDERS: string[] = [
  ACCESS_PROVIDERS.CLOUDFLARE,
  ACCESS_PROVIDERS.ALIYUN,
  ACCESS_PROVIDERS.HUAWEICLOUD,
  ACCESS_PROVIDERS.TENCENTCLOUD,
];

export const isDnsManagedAccessProvider = (provider?: string | null): boolean => {
  return !!provider && DNS_MANAGED_ACCESS_PROVIDERS.includes(provider);
};

export const DNS_AUDIT_ACTIONS = Object.freeze([
  "zone.manage",
  "zone.unmanage",
  "zone.sync",
  "zone.update",
  "zone.rdap_refresh",
  "record.create",
  "record.update",
  "record.delete",
  "record.enable",
  "record.disable",
  "reminder.send",
  "settings.update",
] as const);

export const DNS_AUDIT_ACTION_LABEL_KEYS: Record<string, string> = {
  "zone.manage": "dns.audit.action.zone_manage",
  "zone.unmanage": "dns.audit.action.zone_unmanage",
  "zone.sync": "dns.audit.action.zone_sync",
  "zone.update": "dns.audit.action.zone_update",
  "zone.rdap_refresh": "dns.audit.action.zone_rdap_refresh",
  "record.create": "dns.audit.action.record_create",
  "record.update": "dns.audit.action.record_update",
  "record.delete": "dns.audit.action.record_delete",
  "record.enable": "dns.audit.action.record_enable",
  "record.disable": "dns.audit.action.record_disable",
  "reminder.send": "dns.audit.action.reminder_send",
  "settings.update": "dns.audit.action.settings_update",
};

export const DNS_SOURCE_LABEL_KEYS: Record<string, string> = {
  web: "dns.audit.source.web",
  batch: "dns.audit.source.batch",
  schedule: "dns.audit.source.schedule",
  system: "dns.audit.source.system",
};

export const DNS_REGISTRATION_SOURCE_LABEL_KEYS: Record<string, string> = {
  unknown: "dns.info.registration.source.unknown",
  rdap: "dns.info.registration.source.rdap",
  whois: "dns.info.registration.source.whois",
  "rdap-parent": "dns.info.registration.source.rdap_parent",
  "whois-parent": "dns.info.registration.source.whois_parent",
  manual: "dns.info.registration.source.manual",
};
