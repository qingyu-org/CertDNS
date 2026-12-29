import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate, useParams, useSearchParams } from "react-router-dom";
import {
  IconArrowLeft,
  IconBell,
  IconCalendar,
  IconCertificate,
  IconHistory,
  IconInfoCircle,
  IconListDetails,
  IconRefresh,
  IconReload,
  IconTrash,
} from "@tabler/icons-react";
import { Alert, App, Avatar, Button, Card, Dropdown, Flex, Skeleton, Space, Tabs, Tag, Typography, theme } from "antd";

import { DnsApiError, getZone, getZoneCapabilities, refreshZoneRDAP, syncZone, unmanageZones } from "@/api/dns";
import { dnsErrorMessage, formatDateTime, zoneSyncColor, zoneSyncErrorTextKey } from "@/components/dns/utils";
import ZoneExpiryTag from "@/components/dns/ZoneExpiryTag";
import Empty from "@/components/Empty";
import { type DnsLine, type DnsProviderCapabilities, type DnsZone } from "@/domain/dns";
import { accessProvidersMap } from "@/domain/provider";
import { useDnsSidebarStore } from "@/stores/dns";
import { unwrapErrMsg } from "@/utils/error";

import DnsZoneAuditTab from "./DnsZoneAuditTab";
import DnsZoneCertificatesTab from "./DnsZoneCertificatesTab";
import DnsZoneInfoTab from "./DnsZoneInfoTab";
import DnsZoneRecordsTab from "./DnsZoneRecordsTab";

const VALID_TABS = ["records", "audit", "info", "certificates"];

const DnsZoneDetail = () => {
  const { zoneId } = useParams<{ zoneId: string }>();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const { t } = useTranslation();
  const { message, modal, notification } = App.useApp();
  const { token: themeToken } = theme.useToken();
  const refreshSidebar = useDnsSidebarStore((s) => s.refresh);

  const zoneIdSafe = zoneId ?? "";

  const tabParam = searchParams.get("tab") || "records";
  const activeTab = VALID_TABS.includes(tabParam) ? tabParam : "records";

  const [zone, setZone] = useState<DnsZone | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");

  const [capabilities, setCapabilities] = useState<DnsProviderCapabilities | null>(null);
  const [lines, setLines] = useState<DnsLine[]>([]);
  const [capsLoading, setCapsLoading] = useState(true);
  const [capsError, setCapsError] = useState("");

  const [syncing, setSyncing] = useState(false);
  const [refreshingRDAP, setRefreshingRDAP] = useState(false);

  const loadZone = async (silent = false) => {
    if (!zoneIdSafe) return;
    if (!silent) setLoading(true);
    try {
      const data = await getZone(zoneIdSafe);
      setZone(data);
      setLoadError("");
    } catch (err) {
      if (!silent) setLoadError(unwrapErrMsg(err));
    } finally {
      if (!silent) setLoading(false);
    }
  };

  const loadCapabilities = async () => {
    if (!zoneIdSafe) return;
    setCapsLoading(true);
    setCapsError("");
    try {
      const res = await getZoneCapabilities(zoneIdSafe);
      setCapabilities(res.capabilities);
      setLines(res.lines ?? res.capabilities?.lines ?? []);
    } catch (err) {
      setCapsError(unwrapErrMsg(err));
    } finally {
      setCapsLoading(false);
    }
  };

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setZone(null);
    loadZone();
    loadCapabilities();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [zoneIdSafe]);

  const handleTabChange = (key: string) => {
    setSearchParams(
      (prev) => {
        if (key === "records") prev.delete("tab");
        else prev.set("tab", key);
        return prev;
      },
      { replace: true }
    );
  };

  const handleSync = async () => {
    if (!zone) return;
    setSyncing(true);
    try {
      await syncZone(zone.id);
      message.success(t("dns.sync_result.succeeded"));
      await loadZone(true);
      refreshSidebar();
    } catch (err) {
      if (err instanceof DnsApiError && err.retryable) {
        notification.warning({ title: t("dns.sync.warning"), description: unwrapErrMsg(err) });
      } else {
        notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
      }
      await loadZone(true);
    } finally {
      setSyncing(false);
    }
  };

  const refreshRDAP = async () => {
    if (!zone) return;
    setRefreshingRDAP(true);
    try {
      const updated = await refreshZoneRDAP(zone.id);
      setZone(updated);
      message.success(t("dns.info.registration.rdap_succeeded"));
    } catch (err) {
      notification.error({ title: t("common.text.request_error"), description: dnsErrorMessage(err, t) });
    } finally {
      setRefreshingRDAP(false);
    }
  };

  const handleRefreshRDAP = () => {
    if (!zone) return;
    if (zone.registration?.source === "manual") {
      modal.confirm({
        title: t("dns.info.registration.restore_auto_confirm_title"),
        content: t("dns.info.registration.restore_auto_confirm_content"),
        okText: t("common.button.confirm"),
        onOk: async () => {
          await refreshRDAP();
        },
      });
      return;
    }
    void refreshRDAP();
  };

  const handleUnmanage = () => {
    if (!zone) return;
    modal.confirm({
      title: t("dns.unmanage.confirm_title"),
      content: (
        <div className="flex flex-col gap-1.5">
          <span>{t("dns.unmanage.confirm_content", { name: zone.name })}</span>
          <Typography.Text className="text-xs" type="secondary">
            {t("dns.unmanage.confirm_note")}
          </Typography.Text>
        </div>
      ),
      icon: (
        <span className="anticon" role="img">
          <IconTrash className="text-error" size="1em" />
        </span>
      ),
      okText: t("common.button.confirm"),
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await unmanageZones([zone.id]);
          message.success(t("dns.unmanage.succeeded"));
          refreshSidebar();
          navigate("/dns", { replace: true });
        } catch (err) {
          notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
          throw err;
        }
      },
    });
  };

  if (loading && !zone) {
    return (
      <div className="px-6 py-4">
        <div className="container">
          <Skeleton active paragraph={{ rows: 8 }} />
        </div>
      </div>
    );
  }

  if (loadError || !zone) {
    return (
      <div className="px-6 py-4">
        <div className="container">
          <Empty
            description={loadError || t("common.text.nodata")}
            icon={<IconInfoCircle size={24} />}
            title={t("dns.info.title")}
            extra={
              <Flex gap={8} justify="center" wrap>
                <Button icon={<IconArrowLeft size="1em" />} onClick={() => navigate("/dns")}>
                  {t("dns.action.back_to_list")}
                </Button>
                <Button icon={<IconReload size="1em" />} type="primary" onClick={() => loadZone()}>
                  {t("common.button.reload")}
                </Button>
              </Flex>
            }
          />
        </div>
      </div>
    );
  }

  const providerIcon = accessProvidersMap.get(zone.accessProvider)?.icon;

  const tabItems = [
    {
      key: "records",
      label: (
        <Space size={6}>
          <IconListDetails size="1.1em" />
          <span>{t("dns.records.title")}</span>
          <Tag className="m-0 tabular-nums" variant="filled">
            {zone.recordCount}
          </Tag>
        </Space>
      ),
      children: (
        <DnsZoneRecordsTab
          key={zone.id}
          capabilities={capabilities}
          capsError={capsError}
          capsLoading={capsLoading}
          lines={lines}
          zone={zone}
          onReloadCaps={loadCapabilities}
          onZoneChanged={() => {
            loadZone(true);
            refreshSidebar();
          }}
        />
      ),
    },
    {
      key: "audit",
      label: (
        <Space size={6}>
          <IconHistory size="1.1em" />
          <span>{t("dns.audit.title")}</span>
        </Space>
      ),
      children: <DnsZoneAuditTab key={zone.id} zoneId={zone.id} />,
    },
    {
      key: "info",
      label: (
        <Space size={6}>
          <IconInfoCircle size="1.1em" />
          <span>{t("dns.info.title")}</span>
        </Space>
      ),
      children: (
        <DnsZoneInfoTab
          zone={zone}
          onUpdated={(updated) => {
            setZone(updated);
            refreshSidebar();
          }}
        />
      ),
    },
    {
      key: "certificates",
      label: (
        <Space size={6}>
          <IconCertificate size="1.1em" />
          <span>{t("dns.certificates.title")}</span>
        </Space>
      ),
      children: <DnsZoneCertificatesTab zoneId={zone.id} />,
    },
  ];

  return (
    <div className="px-6 py-4">
      <div className="container">
        <Card className="mb-4 overflow-hidden" size="small" styles={{ body: { padding: "16px 20px" } }}>
          <Flex align="flex-start" gap={12} justify="space-between" wrap>
            <Flex align="flex-start" className="min-w-0 lg:flex-1" gap={12}>
              <Button aria-label={t("dns.action.back_to_list")} className="shrink-0" icon={<IconArrowLeft size="1.15em" />} onClick={() => navigate("/dns")} />
              {providerIcon && <Avatar className="shrink-0 bg-stone-50 shadow-sm max-sm:hidden" shape="square" size={40} src={providerIcon} />}
              <div className="min-w-0">
                <Flex align="center" gap={8} wrap>
                  <Typography.Title className="m-0 break-all" level={3}>
                    {zone.name}
                  </Typography.Title>
                  <ZoneExpiryTag zone={zone} />
                  {zone.state !== "active" && (
                    <Tag className={zone.lastErrorKey ? "m-0 max-sm:hidden" : "m-0"} color={zoneSyncColor(zone.state)} variant="filled">
                      {t(zone.state === "sync_warning" ? "dns.status.sync_warning" : "dns.status.sync_error")}
                    </Tag>
                  )}
                </Flex>
                <Flex align="center" className="mt-2 text-xs sm:text-[13px]" gap={8} style={{ color: themeToken.colorTextSecondary }} wrap>
                  <Flex align="center" className="min-w-0" gap={6}>
                    {providerIcon && <img alt="" className="size-4 shrink-0 object-contain sm:hidden" src={providerIcon} />}
                    <span className="font-medium" style={{ color: themeToken.colorText }}>
                      {zone.providerName || zone.providerKey}
                    </span>
                    {zone.accessName && (
                      <span className="text-xs" style={{ color: themeToken.colorTextSecondary }}>
                        · {zone.accessName}
                      </span>
                    )}
                    {zone.accessDeleted && (
                      <Tag className="m-0" variant="filled" color="error">
                        {t("dns.info.access_deleted")}
                      </Tag>
                    )}
                  </Flex>
                  <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
                    <IconCalendar className="shrink-0" size={13} style={{ color: themeToken.colorTextTertiary }} />
                    {t("dns.info.managed_at")}: {formatDateTime(zone.managedAt)}
                  </span>
                  <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
                    <IconRefresh className="shrink-0" size={13} style={{ color: themeToken.colorTextTertiary }} />
                    {t("dns.info.last_sync")}: {formatDateTime(zone.lastSyncAt)}
                  </span>
                </Flex>
              </div>
            </Flex>

            <Flex className="shrink-0" gap={8} wrap>
              <Button icon={<IconRefresh size="1.1em" />} loading={syncing} onClick={handleSync}>
                {t("dns.action.sync")}
              </Button>
              <Button disabled={zone.registration?.locked} icon={<IconBell size="1.1em" />} loading={refreshingRDAP} onClick={handleRefreshRDAP}>
                {t("dns.action.refresh_rdap")}
              </Button>
              <Dropdown
                menu={{
                  items: [
                    {
                      key: "unmanage",
                      danger: true,
                      icon: <IconTrash size="1em" />,
                      label: t("dns.action.unmanage"),
                      onClick: handleUnmanage,
                    },
                  ],
                }}
                trigger={["click"]}
              >
                <Button icon={<IconTrash size="1.1em" />} />
              </Dropdown>
            </Flex>
          </Flex>

          {zone.state !== "active" && zone.lastErrorKey && (
            <Alert
              action={
                <Button loading={syncing} size="small" onClick={handleSync}>
                  {t("dns.action.retry_sync")}
                </Button>
              }
              className="mt-3"
              description={zone.state === "sync_warning" ? t("dns.sync.warning_detail") : undefined}
              showIcon
              title={<span className="text-[13px]/5 font-medium wrap-break-word">{t(zoneSyncErrorTextKey(zone.state), { key: zone.lastErrorKey })}</span>}
              type={zone.state === "sync_error" ? "error" : "warning"}
            />
          )}
        </Card>

        <Tabs activeKey={activeTab} destroyOnHidden items={tabItems} size="large" onChange={handleTabChange} />
      </div>
    </div>
  );
};

export default DnsZoneDetail;
