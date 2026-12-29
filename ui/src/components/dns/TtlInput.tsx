import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Flex, InputNumber, Segmented, Typography } from "antd";

import { type TtlCapabilities, defaultManualTtl, ttlBounds } from "@/components/dns/ttl";

export interface TtlInputProps {
  value?: number | null;
  onChange?: (value: number | null) => void;
  capabilities: TtlCapabilities;
  disabled?: boolean;
  lockedAuto?: boolean;
}

const TtlInput = ({ value, onChange, capabilities, disabled, lockedAuto }: TtlInputProps) => {
  const { t } = useTranslation();
  const { min, max } = ttlBounds(capabilities);
  const supportsAuto = !!capabilities.supportsAutoTtl;
  const auto = supportsAuto && value === 1;
  const initialCustom = typeof value === "number" && value !== 1 && value >= min && value <= max ? value : defaultManualTtl(capabilities);
  const lastCustomRef = useRef(initialCustom);

  useEffect(() => {
    if (typeof value === "number" && value !== 1 && value >= min && value <= max) {
      lastCustomRef.current = value;
    }
  }, [value, min, max]);

  if (!supportsAuto) {
    return (
      <InputNumber
        className="w-full"
        disabled={disabled}
        max={max}
        min={min}
        placeholder={`${min}-${max}`}
        precision={0}
        value={typeof value === "number" ? value : null}
        onChange={(next) => onChange?.(typeof next === "number" ? next : null)}
      />
    );
  }

  const inputDisabled = !!disabled || !!lockedAuto;

  return (
    <Flex align="center" gap={8} wrap>
      <Segmented
        disabled={inputDisabled}
        options={[
          { label: t("dns.form.ttl_auto"), value: "auto" },
          { label: t("dns.form.ttl_custom"), value: "custom" },
        ]}
        value={auto ? "auto" : "custom"}
        onChange={(next) => {
          if (next === "auto") {
            if (typeof value === "number" && value !== 1 && value >= min && value <= max) {
              lastCustomRef.current = value;
            }
            onChange?.(1);
          } else {
            onChange?.(lastCustomRef.current);
          }
        }}
      />
      {auto ? (
        <Typography.Text className="text-xs" type="secondary">
          {t("dns.form.ttl_auto_value")}
        </Typography.Text>
      ) : (
        <InputNumber
          className="min-w-36 flex-1"
          disabled={inputDisabled}
          max={max}
          min={min}
          placeholder={`${min}-${max}`}
          precision={0}
          value={typeof value === "number" ? value : null}
          onChange={(next) => {
            const num = typeof next === "number" ? next : null;
            if (num !== null && Number.isInteger(num) && num >= min && num <= max) {
              lastCustomRef.current = num;
            }
            onChange?.(num);
          }}
        />
      )}
    </Flex>
  );
};

export default TtlInput;
