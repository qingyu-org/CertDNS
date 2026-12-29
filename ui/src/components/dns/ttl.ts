import { type DnsProviderCapabilities } from "@/domain/dns";

export type TtlCapabilities = Pick<DnsProviderCapabilities, "supportsAutoTtl" | "minTtl" | "maxTtl" | "defaultTtl">;

export const ttlBounds = (capabilities: TtlCapabilities) => {
  const min = Math.max(1, capabilities.minTtl || 1);
  const max = Math.max(min, capabilities.maxTtl || 86400);
  return { min, max };
};

export const defaultManualTtl = (capabilities: TtlCapabilities) => {
  const { min, max } = ttlBounds(capabilities);
  const candidate = capabilities.defaultTtl > 1 ? capabilities.defaultTtl : 600;
  return Math.min(Math.max(candidate, min), max);
};

export const defaultRecordTtl = (capabilities: TtlCapabilities) => {
  const { min, max } = ttlBounds(capabilities);
  if (capabilities.supportsAutoTtl && capabilities.defaultTtl === 1) {
    return 1;
  }
  const candidate = capabilities.defaultTtl > 0 ? capabilities.defaultTtl : defaultManualTtl(capabilities);
  return Math.min(Math.max(candidate, min), max);
};

export const isValidTtl = (capabilities: TtlCapabilities, value: number | null | undefined): boolean => {
  if (value === null || value === undefined || !Number.isInteger(value)) return false;
  if (capabilities.supportsAutoTtl && value === 1) return true;
  const { min, max } = ttlBounds(capabilities);
  return value >= min && value <= max;
};
