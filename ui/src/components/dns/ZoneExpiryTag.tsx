import { useTranslation } from "react-i18next";
import { Tag, Typography } from "antd";

import { type DnsZone } from "@/domain/dns";

import { daysRemainingText, expiryStateColor, expiryStateLabelKey, formatDate } from "./utils";

export interface ZoneExpiryTagProps {
  zone: Pick<DnsZone, "expiryState" | "registration">;
  /** Show the expiry date and remaining days beneath the tag. */
  detailed?: boolean;
}

const ZoneExpiryTag = ({ zone, detailed }: ZoneExpiryTagProps) => {
  const { t } = useTranslation();

  const state = zone.expiryState || "unknown";
  const expiresAt = zone.registration?.expiresAt;

  if (!detailed) {
    return (
      <Tag color={expiryStateColor(state)} variant="filled">
        {t(expiryStateLabelKey(state))}
      </Tag>
    );
  }

  return (
    <div className="flex max-w-full flex-col gap-1">
      <div>
        <Tag color={expiryStateColor(state)} variant="filled">
          {t(expiryStateLabelKey(state))}
        </Tag>
      </div>
      <Typography.Text ellipsis type="secondary">
        {expiresAt ? formatDate(expiresAt) : t("dns.expiry.no_expiry")}
        {expiresAt ? ` · ${daysRemainingText(t, zone.registration, state)}` : ""}
      </Typography.Text>
    </div>
  );
};

export default ZoneExpiryTag;
