import {
  type Icon,
  IconArrowBackUp,
  IconFileText,
  IconLink,
  IconMail,
  IconPlugConnected,
  IconServer,
  IconShieldLock,
  IconTag,
  IconWorld,
} from "@tabler/icons-react";

export type RecordTypeTone = "blue" | "purple" | "green" | "amber" | "red" | "cyan" | "gray";

export interface RecordTypePreset {
  tone: RecordTypeTone;
  icon: Icon;
}

const DEFAULT_PRESET: RecordTypePreset = { tone: "gray", icon: IconTag };

const RECORD_TYPE_PRESETS: Record<string, RecordTypePreset> = {
  A: { tone: "blue", icon: IconWorld },
  AAAA: { tone: "blue", icon: IconWorld },
  CNAME: { tone: "purple", icon: IconLink },
  TXT: { tone: "gray", icon: IconFileText },
  MX: { tone: "amber", icon: IconMail },
  NS: { tone: "green", icon: IconServer },
  SRV: { tone: "cyan", icon: IconPlugConnected },
  CAA: { tone: "red", icon: IconShieldLock },
  PTR: { tone: "cyan", icon: IconArrowBackUp },
};

export const recordTypeLabel = (type: string): string => type.trim().toUpperCase();

export const getRecordTypePreset = (type: string): RecordTypePreset => RECORD_TYPE_PRESETS[recordTypeLabel(type)] ?? DEFAULT_PRESET;

/** Accent CSS variable for a record type, shared by type pills and card accents. */
export const recordTypeAccent = (type: string): string => `var(--dns-type-${getRecordTypePreset(type).tone})`;
