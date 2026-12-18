import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconReload } from "@tabler/icons-react";
import { Button, Skeleton } from "antd";

import Empty from "@/components/Empty";
import { unwrapErrMsg } from "@/utils/error";

export interface DnsEmptyStateProps {
  loading?: boolean;
  error?: unknown;
  onRetry?: () => void;
  /** Whether a filter is active; renders a reset prompt instead of the first-run state. */
  filtered?: boolean;
  onReset?: () => void;
  icon: ReactNode;
  title?: ReactNode;
  description?: ReactNode;
  extra?: ReactNode;
}

/** Shared loading, error, filtered and first-run empty states for DNS lists. */
const DnsEmptyState = ({ loading, error, onRetry, filtered, onReset, icon, title, description, extra }: DnsEmptyStateProps) => {
  const { t } = useTranslation();

  if (loading) {
    return <Skeleton active />;
  }
  if (error) {
    return (
      <Empty
        description={unwrapErrMsg(error)}
        icon={icon}
        title={t("common.text.nodata_failed")}
        extra={
          onRetry ? (
            <Button icon={<IconReload size="1em" />} onClick={onRetry}>
              {t("common.button.reload")}
            </Button>
          ) : undefined
        }
      />
    );
  }
  if (filtered) {
    return (
      <Empty
        description={t("common.text.nodata")}
        icon={icon}
        title={t("common.text.nodata")}
        extra={
          onReset ? (
            <Button icon={<IconReload size="1em" />} onClick={onReset}>
              {t("dns.filter.reset")}
            </Button>
          ) : undefined
        }
      />
    );
  }
  return <Empty description={description} icon={icon} title={title} extra={extra} />;
};

export default DnsEmptyState;
