import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate, useParams, useSearchParams } from "react-router-dom";
import {
  IconArrowLeft,
  IconBell,
  IconCertificate,
  IconHistory,
  IconInfoCircle,
  IconListDetails,
  IconRefresh,
  IconReload,
  IconTrash,
} from "@tabler/icons-react";
import { App, Button, Card, Dropdown, Flex, Skeleton, Space, Tabs, Tag, Typography } from "antd";

import { getDnsErrorMessage, getZone, getZoneCapabilities, refreshZoneRDAP, syncZone, unmanageZones } from "@/api/dns";
import { formatDateTime } from "@/components/dns/utils";
import ZoneExpiryTag from "@/components/dns/ZoneExpiryTag";
import Empty from "@/components/Empty";
import { type DnsLine, type DnsProviderCapabilities, type DnsZone } from "@/domain/dns";
import { useDnsSidebarStore } from "@/stores/dns";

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
  const { modal, notification } = App.useApp();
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
      if (!silent) setLoadError(getDnsErrorMessage(err));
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
      setCapsError(getDnsErrorMessage(err));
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
      notification.success({ title: t("dns.sync_result.succeeded") });
      await loadZone(true);
      refreshSidebar();
    } catch (err) {
      notification.error({ title: t("dns.sync_result.failed"), description: getDnsErrorMessage(err) });
      await loadZone(true);
    } finally {
      setSyncing(false);
    }
  };

  const handleRefreshRDAP = async () => {
    if (!zone) return;
    setRefreshingRDAP(true);
    try {
      const updated = await refreshZoneRDAP(zone.id);
      setZone(updated);
      notification.success({ title: t("dns.info.registration.rdap_succeeded") });
    } catch (err) {
      notification.error({ title: t("dns.info.registration.rdap_failed"), description: getDnsErrorMessage(err) });
    } finally {
      setRefreshingRDAP(false);
    }
  };

  const handleUnmanage = () => {
    if (!zone) return;
    modal.confirm({
      title: t("dns.unmanage.confirm_title"),
      content: <span dangerouslySetInnerHTML={{ __html: t("dns.unmanage.confirm_content", { name: zone.name }) }} />,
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
          notification.success({ title: t("dns.unmanage.succeeded") });
          refreshSidebar();
          navigate("/dns", { replace: true });
        } catch (err) {
          notification.error({ title: t("common.text.request_error"), description: getDnsErrorMessage(err) });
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

  const tabItems = [
    {
      key: "records",
      label: (
        <Space size={6}>
          <IconListDetails size="1.1em" />
          <span>{t("dns.records.title")}</span>
          <Tag className="m-0" bordered={false}>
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
        <Card className="mb-4" size="small" styles={{ body: { padding: "14px 16px" } }}>
          <Flex align="flex-start" gap={12} justify="space-between" wrap>
            <Flex align="flex-start" className="min-w-0" gap={10}>
              <Button aria-label={t("dns.action.back_to_list")} icon={<IconArrowLeft size="1.15em" />} onClick={() => navigate("/dns")} />
              <div className="min-w-0">
                <Flex align="center" gap={8} wrap>
                  <Typography.Title className="m-0 break-all" level={3}>
                    {zone.name}
                  </Typography.Title>
                  <ZoneExpiryTag zone={zone} />
                  {zone.state === "sync_error" && (
                    <Tag bordered={false} color="error">
                      {t("dns.status.sync_error")}
                    </Tag>
                  )}
                </Flex>
                <Flex align="center" className="mt-1" gap={6} wrap>
                  <Tag bordered={false} color="processing">
                    {zone.providerName || zone.providerKey}
                  </Tag>
                  {zone.accessName && <Tag bordered={false}>{zone.accessName}</Tag>}
                  {zone.accessDeleted && (
                    <Tag bordered={false} color="error">
                      {t("dns.info.access_deleted")}
                    </Tag>
                  )}
                  <Typography.Text type="secondary">
                    {t("dns.info.managed_at")}: {formatDateTime(zone.managedAt)}
                  </Typography.Text>
                  <Typography.Text type="secondary">·</Typography.Text>
                  <Typography.Text type="secondary">
                    {t("dns.info.last_sync")}: {formatDateTime(zone.lastSyncAt)}
                  </Typography.Text>
                </Flex>
              </div>
            </Flex>

            <Flex gap={8} wrap>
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

          {zone.state === "sync_error" && zone.lastErrorKey && (
            <Typography.Text className="mt-2 block" type="danger">
              {t("dns.sync.error_with_key", { key: zone.lastErrorKey })}
            </Typography.Text>
          )}
        </Card>

        <Tabs activeKey={activeTab} destroyOnHidden items={tabItems} size="large" onChange={handleTabChange} />
      </div>
    </div>
  );
};

export default DnsZoneDetail;
