import { type CSSProperties, useMemo } from "react";
import { TreeSelect } from "antd";

import { buildLineTree } from "@/components/dns/lineTree";
import { type DnsLine } from "@/domain/dns";

export interface LineSelectProps {
  id?: string;
  lines: DnsLine[];
  value?: string;
  onChange?: (value?: string) => void;
  onOpenChange?: (open: boolean) => void;
  placeholder?: string;
  loading?: boolean;
  allowClear?: boolean;
  className?: string;
  style?: CSSProperties;
  "aria-label"?: string;
}

const LineSelect = ({
  id,
  lines,
  value,
  onChange,
  onOpenChange,
  placeholder,
  loading,
  allowClear = false,
  className,
  style,
  "aria-label": ariaLabel,
}: LineSelectProps) => {
  const treeData = useMemo(() => buildLineTree(lines), [lines]);
  const treeDefaultExpandAll = lines.length <= 60;

  return (
    <TreeSelect
      allowClear={allowClear}
      aria-label={ariaLabel}
      className={className}
      id={id}
      loading={loading}
      placeholder={placeholder}
      popupMatchSelectWidth={false}
      showSearch
      style={style}
      treeData={treeData}
      treeDefaultExpandAll={treeDefaultExpandAll}
      treeLine
      treeNodeFilterProp="title"
      value={value || undefined}
      onChange={(next) => onChange?.(next === undefined || next === null || next === "" ? undefined : String(next))}
      onOpenChange={(open) => onOpenChange?.(open)}
    />
  );
};

export default LineSelect;
