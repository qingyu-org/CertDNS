import type { CSSProperties } from "react";

import { getRecordTypePreset, recordTypeAccent, recordTypeLabel } from "./recordTypes";

export interface RecordTypeTagProps {
  type: string;
  className?: string;
}

/** Compact pill showing a DNS record type with a per-type accent and icon. */
const RecordTypeTag = ({ type, className }: RecordTypeTagProps) => {
  const label = recordTypeLabel(type);
  const { icon: Icon } = getRecordTypePreset(label);
  const accent = recordTypeAccent(label);
  const style: CSSProperties = {
    color: accent,
    backgroundColor: `color-mix(in srgb, ${accent} 12%, transparent)`,
    borderColor: `color-mix(in srgb, ${accent} 30%, transparent)`,
  };

  return (
    <span
      className={`inline-flex shrink-0 items-center gap-1 rounded-md border px-1.5 py-0.5 font-mono text-[11px]/4 font-semibold tracking-wide ${className ?? ""}`}
      data-record-type={label}
      style={style}
    >
      <Icon aria-hidden="true" size={12} stroke={2} />
      <span>{label || "—"}</span>
    </span>
  );
};

export default RecordTypeTag;
