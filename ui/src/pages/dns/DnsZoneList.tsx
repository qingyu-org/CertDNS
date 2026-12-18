import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate, useSearchParams } from "react-router-dom";
import {
  IconAlertTriangle,
  IconBell,
  IconCalendar,
  IconDots,
  IconExternalLink,
  IconListDetails,
  IconPlus,
  IconRefresh,
  IconReload,
  IconTrash,
  IconWorld,
} from "@tabler/icons-react";
import { useMount, useRequest } from "ahooks";
import {
  App,
  Button,
  Card,
  Checkbox,
  Col,
  Dropdown,
  Flex,
  Input,
  Pagination,
  Row,
  Select,
  Skeleton,
  Space,
  Spin,
  Statistic,
  Table,
  type TableProps,
  Tag,
  Tooltip,
  Typography,
  theme,
} from "antd";
import { ClientResponseError } from "pocketbase";

import { type ListZonesParams, getAccounts, getDnsErrorMessage, getSummary, listZones, refreshZoneRDAP, syncZones, unmanageZones } from "@/api/dns";
import DnsSettingsModal from "@/components/dns/DnsSettingsModal";
import { daysRemainingText, formatDate, formatDateTime } from "@/components/dns/utils";
import ZoneExpiryTag from "@/components/dns/ZoneExpiryTag";
import ZoneOnboardModal from "@/components/dns/ZoneOnboardModal";
import Empty from "@/components/Empty";
import { DNS_EXPIRY_STATES, type DnsAccount, type DnsSummary, type DnsZone, type DnsZoneBatchResult } from "@/domain/dns";
import { accessProvidersMap } from "@/domain/provider";
import { useAppSettings, useIsMobile } from "@/hooks";
import { useDnsSidebarStore } from "@/stores/dns";

interface ZoneFilters {
  keyword: string;
  accountId: string;
  providerKey: string;
  state: string;
  expiry: string;
}

const EXPIRY_FILTER_OPTIONS = [
  DNS_EXPIRY_STATES.OK,
  DNS_EXPIRY_STATES.WITHIN_30D,
  DNS_EXPIRY_STATES.WITHIN_7D,
  DNS_EXPIRY_STATES.EXPIRED,
  DNS_EXPIRY_STATES.UNKNOWN,
];

const DnsZoneList = () => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const { notification, modal } = App.useApp();
  const { token: themeToken } = theme.useToken();
  const { appSettings: globalAppSettings } = useAppSettings();
  const isMobile = useIsMobile();

  const refreshSidebar = useDnsSidebarStore((s) => s.refresh);

  const [filters, setFilters] = useState<ZoneFilters>({
    keyword: searchParams.get("keyword") ?? "",
    accountId: searchParams.get("accountId") ?? "",
    providerKey: searchParams.get("providerKey") ?? "",
    state: searchParams.get("state") ?? "",
    expiry: searchParams.get("expiry") ?? "",
  });
  const [searchInput, setSearchInput] = useState(filters.keyword);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(globalAppSettings.defaultPerPage || 20);
  const [sortBy, setSortBy] = useState<ListZonesParams["sortBy"]>("name");
  const [sortOrder, setSortOrder] = useState<"asc" | "desc">("asc");
  const [tableData, setTableData] = useState<DnsZone[]>([]);
  const [tableTotal, setTableTotal] = useState(0);
  const [summary, setSummary] = useState<DnsSummary | null>(null);
  const [selectedRowKeys, setSelectedRowKeys] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  const [accounts, setAccounts] = useState<DnsAccount[]>([]);
  const [onboardOpen, setOnboardOpen] = useState(false);
  const [onboardAccessId, setOnboardAccessId] = useState<string | undefined>();
  const [settingsOpen, setSettingsOpen] = useState(false);

  const loadAccounts = () => {
    getAccounts()
      .then((items) => setAccounts(items.filter((a) => !a.accessDeleted)))
      .catch(() => void 0);
  };

  useMount(() => {
    loadAccounts();
    refreshSidebar();
  });

  // Open the onboarding modal directly when navigated from credential creation.
  const pickHandledRef = useRef(false);
  useEffect(() => {
    const pick = searchParams.get("pick");
    if (pick && !pickHandledRef.current) {
      pickHandledRef.current = true;
      setOnboardAccessId(pick);
      setOnboardOpen(true);
      setSearchParams(
        (prev) => {
          prev.delete("pick");
          return prev;
        },
        { replace: true }
      );
    }
  }, [searchParams, setSearchParams]);

  const {
    loading,
    error,
    run: refreshData,
  } = useRequest(
    async () => {
      const [zonesRes, summaryRes] = await Promise.all([
        listZones({
          keyword: filters.keyword || undefined,
          accountId: filters.accountId || undefined,
          providerKey: filters.providerKey || undefined,
          state: filters.state || undefined,
          expiry: filters.expiry || undefined,
          page,
          perPage: pageSize,
          sortBy,
          sortOrder,
        }),
        getSummary(),
      ]);
      setSummary(summaryRes);
      setTableData(zonesRes.items ?? []);
      setTableTotal(zonesRes.totalItems ?? 0);
      setSelectedRowKeys([]);
      return zonesRes;
    },
    {
      refreshDeps: [filters, page, pageSize, sortBy, sortOrder],
      onError: (err) => {
        if (err instanceof ClientResponseError && err.isAbort) return;
        console.error(err);
      },
    }
  );

  // Keep the sidebar synchronised with zone changes.
  useEffect(() => {
    refreshSidebar();
  }, [tableData, refreshSidebar]);

  const providerOptions = useMemo(() => {
    const map = new Map<string, string>();
    accounts.forEach((a) => {
      if (!map.has(a.providerKey)) map.set(a.providerKey, a.providerName || a.providerKey);
    });
    return Array.from(map.entries()).map(([value, label]) => ({ value, label }));
  }, [accounts]);

  const hasActiveFilters = !!(filters.keyword || filters.accountId || filters.providerKey || filters.state || filters.expiry);

  const applyFilters = (patch: Partial<ZoneFilters>) => {
    setFilters((prev) => ({ ...prev, ...patch }));
    setPage(1);
  };

  const handleResetFilters = () => {
    setSearchInput("");
    setFilters({ keyword: "", accountId: "", providerKey: "", state: "", expiry: "" });
    setPage(1);
  };

  const refreshAll = () => {
    refreshData();
    loadAccounts();
    refreshSidebar();
  };

  const notifyZoneBatch = (res: DnsZoneBatchResult, successKey: string) => {
    if (res.failed > 0) {
      const failed = res.items.filter((i) => !i.success);
      notification.warning({
        title: t("dns.action.sync"),
        description: (
          <div className="flex flex-col gap-1">
            <span>{t("dns.sync_result.batch_result", { succeeded: res.succeeded, failed: res.failed })}</span>
            {failed.slice(0, 3).map((item, idx) => (
              <span key={`${item.zoneId}-${idx}`} className="text-xs">
                {item.name || item.zoneId}: {item.message || item.errorKey}
              </span>
            ))}
          </div>
        ),
      });
    } else {
      notification.success({ title: t(successKey), description: t("dns.sync_result.batch_result", { succeeded: res.succeeded, failed: res.failed }) });
    }
  };

  const handleSyncSelected = async () => {
    if (selectedRowKeys.length === 0 || busy) return;
    setBusy(true);
    try {
      const res = await syncZones(selectedRowKeys);
      notifyZoneBatch(res, "dns.sync_result.succeeded");
      refreshAll();
    } catch (err) {
      notification.error({ title: t("common.text.request_error"), description: getDnsErrorMessage(err) });
    } finally {
      setBusy(false);
    }
  };

  const handleSyncZone = async (zone: DnsZone) => {
    setBusy(true);
    try {
      const res = await syncZones([zone.id]);
      notifyZoneBatch(res, "dns.sync_result.succeeded");
      refreshAll();
    } catch (err) {
      notification.error({ title: t("common.text.request_error"), description: getDnsErrorMessage(err) });
    } finally {
      setBusy(false);
    }
  };

  const handleRefreshRDAP = async (zone: DnsZone) => {
    setBusy(true);
    try {
      await refreshZoneRDAP(zone.id);
      notification.success({ title: t("dns.info.registration.rdap_succeeded") });
      refreshAll();
    } catch (err) {
      notification.error({ title: t("dns.info.registration.rdap_failed"), description: getDnsErrorMessage(err) });
    } finally {
      setBusy(false);
    }
  };

  const confirmUnmanage = (zoneIds: string[], zoneName?: string) => {
    const isBatch = zoneIds.length > 1;
    modal.confirm({
      title: isBatch ? t("dns.unmanage.confirm_batch_title") : t("dns.unmanage.confirm_title"),
      content: (
        <span
          dangerouslySetInnerHTML={{
            __html: isBatch ? t("dns.unmanage.confirm_batch_content", { num: zoneIds.length }) : t("dns.unmanage.confirm_content", { name: zoneName ?? "" }),
          }}
        />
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
          const res = await unmanageZones(zoneIds);
          if (res.failed > 0) {
            notification.warning({
              title: t("common.text.operation_failed"),
              description: t("dns.unmanage.batch_result", { succeeded: res.succeeded, failed: res.failed }),
            });
          } else {
            notification.success({ title: t("dns.unmanage.succeeded") });
          }
          refreshAll();
        } catch (err) {
          notification.error({ title: t("common.text.request_error"), description: getDnsErrorMessage(err) });
          throw err;
        }
      },
    });
  };

  const renderZoneActions = (record: DnsZone) => (
    <Dropdown
      menu={{
        items: [
          {
            key: "open",
            icon: <IconExternalLink size="1em" />,
            label: t("dns.action.enter"),
            onClick: () => navigate(`/dns/${record.id}`),
          },
          {
            key: "sync",
            icon: <IconRefresh size="1em" />,
            label: t("dns.action.sync"),
            onClick: () => handleSyncZone(record),
          },
          {
            key: "rdap",
            icon: <IconCalendar size="1em" />,
            disabled: record.registration?.locked,
            label: t("dns.action.refresh_rdap"),
            onClick: () => handleRefreshRDAP(record),
          },
          { type: "divider" },
          {
            key: "unmanage",
            danger: true,
            icon: <IconTrash size="1em" />,
            label: t("dns.action.unmanage"),
            onClick: () => confirmUnmanage([record.id], record.name),
          },
        ],
      }}
      trigger={["click"]}
    >
      <Button icon={<IconDots size="1.25em" />} loading={busy} type="text" onClick={(e) => e.stopPropagation()} />
    </Dropdown>
  );

  const columns: TableProps<DnsZone>["columns"] = [
    {
      key: "name",
      title: t("dns.table.domain"),
      sorter: true,
      sortOrder: sortBy === "name" ? (sortOrder === "asc" ? "ascend" : "descend") : undefined,
      width: 190,
      render: (_, record) => {
        const providerIcon = accessProvidersMap.get(record.accessProvider)?.icon;
        return (
          <div className="flex min-w-0 flex-col gap-0.5">
            <Flex align="center" gap={6}>
              <Typography.Link
                className="min-w-0 font-medium"
                ellipsis
                onClick={(e) => {
                  e.stopPropagation();
                  navigate(`/dns/${record.id}`);
                }}
              >
                {record.name}
              </Typography.Link>
            </Flex>
            <span className="flex min-w-0 items-center gap-1.5 text-xs" style={{ color: themeToken.colorTextSecondary }}>
              {providerIcon ? <img alt="" className="size-3.5 shrink-0 object-contain" src={providerIcon} /> : <IconWorld className="shrink-0" size={13} />}
              <span className="truncate">
                {record.providerName}
                {record.accessName ? ` · ${record.accessName}` : ""}
              </span>
            </span>
            {record.accessDeleted && (
              <Tag variant="filled" color="error" className="w-fit">
                {t("dns.info.access_deleted")}
              </Tag>
            )}
          </div>
        );
      },
    },
    {
      key: "expiryState",
      title: t("dns.table.expiry"),
      sorter: true,
      sortOrder: sortBy === "expiresAt" ? (sortOrder === "asc" ? "ascend" : "descend") : undefined,
      width: 150,
      render: (_, record) => <ZoneExpiryTag detailed zone={record} />,
    },
    {
      key: "recordCount",
      title: t("dns.table.records"),
      sorter: true,
      sortOrder: sortBy === "recordCount" ? (sortOrder === "asc" ? "ascend" : "descend") : undefined,
      align: "right",
      width: 88,
      render: (_, record) => (
        <Typography.Link
          onClick={(e) => {
            e.stopPropagation();
            navigate(`/dns/${record.id}`);
          }}
        >
          {record.recordCount}
        </Typography.Link>
      ),
    },
    {
      key: "reminder",
      title: t("dns.table.reminder"),
      width: 100,
      render: (_, record) => (
        <div className="flex flex-col gap-0.5">
          <Tag variant="filled" color={record.reminderEnabled ? "processing" : "default"} className="w-fit">
            {record.reminderEnabled ? t("dns.reminder.enabled") : t("dns.reminder.disabled")}
          </Tag>
          <Typography.Text type="secondary">
            {record.reminderDays > 0 ? t("dns.expiry.left_days", { num: record.reminderDays }) : t("dns.reminder.global_days")}
          </Typography.Text>
        </div>
      ),
    },
    {
      key: "sync",
      title: t("dns.table.sync"),
      sorter: true,
      sortOrder: sortBy === "lastSyncAt" ? (sortOrder === "asc" ? "ascend" : "descend") : undefined,
      width: 160,
      render: (_, record) => (
        <div className="flex max-w-full flex-col gap-0.5">
          {record.state === "sync_error" ? (
            <Tag variant="filled" color="error" className="w-fit">
              {t("dns.sync.error")}
            </Tag>
          ) : (
            <Tag variant="filled" color="success" className="w-fit">
              {t("dns.sync.ok")}
            </Tag>
          )}
          <Typography.Text className="text-xs" ellipsis type={record.state === "sync_error" ? "danger" : "secondary"}>
            {record.state === "sync_error" && record.lastErrorKey
              ? t("dns.sync.error_with_key", { key: record.lastErrorKey })
              : record.lastSyncAt
                ? formatDateTime(record.lastSyncAt)
                : t("dns.sync.never")}
          </Typography.Text>
        </div>
      ),
    },
    {
      key: "managedAt",
      title: t("dns.table.managed_at"),
      sorter: true,
      sortOrder: sortBy === "managedAt" ? (sortOrder === "asc" ? "ascend" : "descend") : undefined,
      width: 150,
      render: (_, record) => <Typography.Text type="secondary">{formatDateTime(record.managedAt)}</Typography.Text>,
    },
    {
      key: "$action",
      title: t("dns.table.actions"),
      align: "end",
      fixed: "right",
      width: 72,
      render: (_, record) => renderZoneActions(record),
      onCell: () => ({
        onClick: (e) => e.stopPropagation(),
      }),
    },
  ];

  const summaryCards: Array<{
    key: string;
    label: string;
    value: number;
    icon: React.ReactNode;
    color: string;
    onClick?: () => void;
  }> = [
    {
      key: "managed",
      label: t("dns.summary.managed_zones"),
      value: summary?.managedZones ?? 0,
      icon: <IconWorld size="1.4em" />,
      color: "var(--color-info)",
      onClick: () => {
        handleResetFilters();
      },
    },
    {
      key: "records",
      label: t("dns.summary.total_records"),
      value: summary?.totalRecords ?? 0,
      icon: <IconDots size="1.4em" />,
      color: "var(--color-info)",
    },
    {
      key: "within7",
      label: t("dns.summary.within_7_days"),
      value: summary?.within7Days ?? 0,
      icon: <IconBell size="1.4em" />,
      color: "var(--color-warning)",
      onClick: () => applyFilters({ expiry: DNS_EXPIRY_STATES.WITHIN_7D }),
    },
    {
      key: "expired",
      label: t("dns.summary.expired"),
      value: summary?.expired ?? 0,
      icon: <IconAlertTriangle size="1.4em" />,
      color: "var(--color-error)",
      onClick: () => applyFilters({ expiry: DNS_EXPIRY_STATES.EXPIRED }),
    },
    {
      key: "unknown",
      label: t("dns.summary.unknown"),
      value: summary?.expiryUnknown ?? 0,
      icon: <IconCalendar size="1.4em" />,
      color: themeToken.colorTextSecondary,
      onClick: () => applyFilters({ expiry: DNS_EXPIRY_STATES.UNKNOWN }),
    },
    {
      key: "syncErrors",
      label: t("dns.summary.sync_errors"),
      value: summary?.syncErrors ?? 0,
      icon: <IconRefresh size="1.4em" />,
      color: "var(--color-warning)",
      onClick: () => applyFilters({ state: "sync_error" }),
    },
  ];

  const emptyContent = loading ? (
    <Skeleton active />
  ) : error ? (
    <Empty
      description={getDnsErrorMessage(error)}
      icon={<IconWorld size={24} />}
      title={t("common.text.nodata_failed")}
      extra={
        <Button icon={<IconReload size="1em" />} onClick={() => refreshData()}>
          {t("common.button.reload")}
        </Button>
      }
    />
  ) : hasActiveFilters ? (
    <Empty
      icon={<IconWorld size={24} />}
      title={t("common.text.nodata")}
      description={t("common.text.nodata")}
      extra={
        <Button icon={<IconReload size="1em" />} onClick={handleResetFilters}>
          {t("dns.filter.reset")}
        </Button>
      }
    />
  ) : (
    <Empty
      icon={<IconWorld size={24} />}
      title={t("dns.page.empty_title")}
      description={t("dns.page.empty_description")}
      extra={
        <Flex gap={8} justify="center" wrap>
          <Button onClick={() => navigate("/accesses/new?usage=dns-hosting")}>{t("dns.action.add_authorization")}</Button>
          <Button
            type="primary"
            onClick={() => {
              setOnboardAccessId(undefined);
              setOnboardOpen(true);
            }}
          >
            {t("dns.action.manage_zones")}
          </Button>
        </Flex>
      }
    />
  );

  const sortValue = `${sortBy}:${sortOrder}`;
  const sortOptions = [
    { value: "name:asc", label: `${t("dns.table.domain")} ↑` },
    { value: "name:desc", label: `${t("dns.table.domain")} ↓` },
    { value: "expiresAt:asc", label: `${t("dns.table.expiry")} ↑` },
    { value: "expiresAt:desc", label: `${t("dns.table.expiry")} ↓` },
    { value: "recordCount:asc", label: `${t("dns.table.records")} ↑` },
    { value: "recordCount:desc", label: `${t("dns.table.records")} ↓` },
    { value: "lastSyncAt:asc", label: `${t("dns.table.sync")} ↑` },
    { value: "lastSyncAt:desc", label: `${t("dns.table.sync")} ↓` },
    { value: "managedAt:asc", label: `${t("dns.table.managed_at")} ↑` },
    { value: "managedAt:desc", label: `${t("dns.table.managed_at")} ↓` },
  ];

  const toggleRowSelection = (id: string, checked: boolean) => {
    setSelectedRowKeys((prev) => (checked ? (prev.includes(id) ? prev : [...prev, id]) : prev.filter((key) => key !== id)));
  };

  const renderMobileZoneCard = (zone: DnsZone) => {
    const providerIcon = accessProvidersMap.get(zone.accessProvider)?.icon;
    const expiresAt = zone.registration?.expiresAt;
    const expiryText = expiresAt ? `${formatDate(expiresAt)} · ${daysRemainingText(t, zone.registration, zone.expiryState)}` : t("dns.expiry.no_expiry");

    return (
      <Card
        key={zone.id}
        className="cursor-pointer overflow-hidden"
        size="small"
        styles={{ body: { padding: "12px 14px" } }}
        onClick={(e) => {
          const target = e.target as HTMLElement;
          if (target.closest("a, button, input, label, .ant-checkbox-wrapper, .ant-dropdown")) return;
          navigate(`/dns/${zone.id}`);
        }}
      >
        <div className="flex items-start gap-3">
          <Checkbox checked={selectedRowKeys.includes(zone.id)} className="mt-1" onChange={(e) => toggleRowSelection(zone.id, e.target.checked)} />
          <div
            className="flex size-10 shrink-0 items-center justify-center rounded-lg border"
            style={{ backgroundColor: themeToken.colorFillQuaternary, borderColor: themeToken.colorBorderSecondary }}
          >
            {providerIcon ? <img alt="" className="size-6 object-contain" src={providerIcon} /> : <IconWorld size={20} />}
          </div>
          <div className="min-w-0 flex-1">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0">
                <Typography.Link
                  className="block truncate text-[15px]/5 font-semibold"
                  onClick={(e) => {
                    e.stopPropagation();
                    navigate(`/dns/${zone.id}`);
                  }}
                >
                  {zone.name}
                </Typography.Link>
                <Typography.Text className="mt-0.5 block truncate text-xs" type="secondary">
                  {zone.providerName}
                  {zone.accessName ? ` · ${zone.accessName}` : ""}
                </Typography.Text>
              </div>
              <div className="-mt-1 -mr-1 shrink-0">{renderZoneActions(zone)}</div>
            </div>

            <Flex wrap gap={6} className="mt-2.5">
              <ZoneExpiryTag zone={zone} />
              <Tag className="m-0 inline-flex items-center gap-1" variant="filled">
                <IconListDetails size={12} />
                {t("dns.table.record_count", { num: zone.recordCount })}
              </Tag>
              <Tooltip title={zone.reminderDays > 0 ? `${t("dns.info.reminder_days")}: ${zone.reminderDays}` : t("dns.reminder.global_days")}>
                <Tag className="m-0 inline-flex items-center gap-1" color={zone.reminderEnabled ? "processing" : "default"} variant="filled">
                  <IconBell size={12} />
                  {zone.reminderEnabled ? t("dns.reminder.enabled") : t("dns.reminder.disabled")}
                </Tag>
              </Tooltip>
              {zone.state === "sync_error" ? (
                <Tag className="m-0 inline-flex items-center gap-1" color="error" variant="filled">
                  <IconRefresh size={12} />
                  {t("dns.sync.error")}
                </Tag>
              ) : (
                <Tag className="m-0 inline-flex items-center gap-1" color="success" variant="filled">
                  <IconRefresh size={12} />
                  {t("dns.sync.ok")}
                </Tag>
              )}
            </Flex>

            <div
              className="mt-2.5 flex flex-col gap-1.5 border-t pt-2 text-xs"
              style={{ borderColor: themeToken.colorBorderSecondary, color: themeToken.colorTextSecondary }}
            >
              <span className="inline-flex items-center gap-1.5">
                <IconCalendar className="shrink-0" size={13} />
                {expiryText}
              </span>
              {zone.accessDeleted && (
                <span className="inline-flex items-start gap-1.5 text-error">
                  <IconAlertTriangle className="mt-0.5 shrink-0" size={13} />
                  {t("dns.info.access_deleted")}
                </span>
              )}
              {zone.state === "sync_error" && zone.lastErrorKey ? (
                <span className="inline-flex items-start gap-1.5 text-error">
                  <IconAlertTriangle className="mt-0.5 shrink-0" size={13} />
                  <span className="min-w-0 wrap-break-word">{t("dns.sync.error_with_key", { key: zone.lastErrorKey })}</span>
                </span>
              ) : (
                <span className="inline-flex items-center gap-1.5">
                  <IconRefresh className="shrink-0" size={13} />
                  {t("dns.info.last_sync")} {formatDateTime(zone.lastSyncAt)}
                </span>
              )}
            </div>
          </div>
        </div>
      </Card>
    );
  };

  return (
    <div className="px-6 py-4">
      <div className="container">
        <Flex align="flex-start" gap={12} justify="space-between" wrap>
          <div>
            <h1>{t("dns.page.heading")}</h1>
            <p className="text-base text-gray-500">{t("dns.page.subheading")}</p>
          </div>
          <div className="grid w-full grid-cols-2 gap-2 sm:flex sm:w-auto sm:flex-wrap sm:items-center">
            <Button icon={<IconBell size="1.1em" />} onClick={() => setSettingsOpen(true)}>
              {t("dns.action.settings")}
            </Button>
            <Button icon={<IconPlus size="1.1em" />} onClick={() => navigate("/accesses/new?usage=dns-hosting")}>
              {t("dns.action.add_authorization")}
            </Button>
            <Button
              icon={<IconWorld size="1.1em" />}
              loading={loading}
              onClick={() => {
                refreshData();
                loadAccounts();
                refreshSidebar();
              }}
            >
              {t("dns.action.refresh")}
            </Button>
            <Button
              icon={<IconPlus size="1.1em" />}
              type="primary"
              onClick={() => {
                setOnboardAccessId(undefined);
                setOnboardOpen(true);
              }}
            >
              {t("dns.action.manage_zones")}
            </Button>
          </div>
        </Flex>
      </div>

      <div className="container">
        <Row className="mt-2" gutter={[12, 12]}>
          {summaryCards.map((card) => (
            <Col key={card.key} xs={12} sm={8} lg={4}>
              <Card
                className="h-full overflow-hidden"
                hoverable={!!card.onClick}
                size="small"
                styles={{ body: { padding: "14px 16px" } }}
                onClick={card.onClick}
              >
                <Flex align="center" gap={12} justify="space-between" wrap={false}>
                  <div className="min-w-0">
                    <Typography.Text className="block truncate text-[13px]" type="secondary">
                      {card.label}
                    </Typography.Text>
                    <Statistic
                      className="tabular-nums"
                      loading={loading && !summary}
                      value={card.value}
                      styles={{ content: { fontSize: 24, fontWeight: 600, lineHeight: 1.25 } }}
                    />
                  </div>
                  <div
                    className="flex size-9 shrink-0 items-center justify-center rounded-full"
                    style={{ color: card.color, backgroundColor: `color-mix(in srgb, ${card.color} 14%, transparent)` }}
                  >
                    {card.icon}
                  </div>
                </Flex>
              </Card>
            </Col>
          ))}
        </Row>

        <div className="mt-4 flex flex-col gap-3">
          <Flex gap={8} wrap="wrap" align="center">
            <Input.Search
              allowClear
              className="w-full sm:w-72"
              placeholder={t("dns.filter.keyword_placeholder")}
              value={searchInput}
              onChange={(e) => {
                setSearchInput(e.target.value);
                if (e.target.value === "") applyFilters({ keyword: "" });
              }}
              onSearch={(value) => applyFilters({ keyword: value.trim() })}
            />
            <Select
              allowClear
              className="w-[calc(50%-4px)] sm:w-40"
              options={accounts.map((a) => ({
                value: a.accessId,
                label: `${a.accessName || a.accessId} · ${a.providerName}`,
              }))}
              placeholder={t("dns.filter.all_accounts")}
              showSearch
              optionFilterProp="label"
              value={filters.accountId || undefined}
              onChange={(value) => applyFilters({ accountId: value ?? "" })}
            />
            <Select
              allowClear
              className="w-[calc(50%-4px)] sm:w-36"
              options={providerOptions}
              placeholder={t("dns.filter.all_providers")}
              value={filters.providerKey || undefined}
              onChange={(value) => applyFilters({ providerKey: value ?? "" })}
            />
            <Select
              allowClear
              className="w-[calc(50%-4px)] sm:w-36"
              options={[
                { value: "active", label: t("dns.filter.state_active") },
                { value: "sync_error", label: t("dns.filter.state_sync_error") },
              ]}
              placeholder={t("dns.filter.all_states")}
              value={filters.state || undefined}
              onChange={(value) => applyFilters({ state: value ?? "" })}
            />
            <Select
              allowClear
              className="w-[calc(50%-4px)] sm:w-40"
              options={EXPIRY_FILTER_OPTIONS.map((v) => ({ value: v, label: t(`dns.expiry.${v === "unknown" ? "unknown" : v}`) }))}
              placeholder={t("dns.filter.all_expiry")}
              value={filters.expiry || undefined}
              onChange={(value) => applyFilters({ expiry: value ?? "" })}
            />
            {isMobile && (
              <Select
                aria-label={t("dns.table.sort")}
                className="w-full"
                options={sortOptions}
                value={sortValue}
                onChange={(value) => {
                  const [nextBy, nextOrder] = value.split(":");
                  setSortBy(nextBy as ListZonesParams["sortBy"]);
                  setSortOrder(nextOrder === "desc" ? "desc" : "asc");
                  setSelectedRowKeys([]);
                  setPage(1);
                }}
              />
            )}
            {hasActiveFilters && (
              <Button className="w-full sm:w-auto" icon={<IconReload size="1em" />} onClick={handleResetFilters}>
                {t("dns.filter.reset")}
              </Button>
            )}
          </Flex>

          {selectedRowKeys.length > 0 && (
            <Flex
              align="center"
              className="rounded-lg border px-3 py-2"
              gap={8}
              justify="space-between"
              style={{ backgroundColor: themeToken.colorFillTertiary, borderColor: themeToken.colorBorderSecondary }}
              wrap
            >
              <Typography.Text strong>{t("dns.batch.selected", { num: selectedRowKeys.length })}</Typography.Text>
              <Space wrap>
                <Button icon={<IconRefresh size="1em" />} loading={busy} size="small" onClick={handleSyncSelected}>
                  {t("dns.action.sync_selected")}
                </Button>
                <Button danger icon={<IconTrash size="1em" />} size="small" onClick={() => confirmUnmanage(selectedRowKeys)}>
                  {t("dns.action.unmanage_selected")}
                </Button>
              </Space>
            </Flex>
          )}

          {isMobile ? (
            loading && tableData.length === 0 ? (
              <Card size="small">
                <Skeleton active paragraph={{ rows: 4 }} />
              </Card>
            ) : tableData.length > 0 ? (
              <>
                <Spin spinning={loading}>
                  <div className="flex flex-col gap-2">{tableData.map(renderMobileZoneCard)}</div>
                </Spin>
                <Flex justify="center" className="pt-1">
                  <Pagination
                    current={page}
                    pageSize={pageSize}
                    total={tableTotal}
                    showSizeChanger={false}
                    showTotal={(total) => t("dns.table.total", { total })}
                    size="small"
                    onChange={(nextPage, nextSize) => {
                      setPage(nextPage);
                      setPageSize(nextSize);
                    }}
                  />
                </Flex>
              </>
            ) : (
              <Card size="small" styles={{ body: { padding: "8px 12px" } }}>
                {emptyContent}
              </Card>
            )
          ) : (
            <Table<DnsZone>
              columns={columns}
              dataSource={tableData}
              loading={loading}
              locale={{ emptyText: emptyContent }}
              pagination={{
                current: page,
                pageSize,
                total: tableTotal,
                showSizeChanger: true,
                showTotal: (total) => t("dns.table.total", { total }),
                onChange: (nextPage, nextSize) => {
                  setPage(nextPage);
                  setPageSize(nextSize);
                },
              }}
              rowClassName="cursor-pointer"
              rowKey={(record) => record.id}
              rowSelection={{
                selectedRowKeys,
                onChange: (keys) => setSelectedRowKeys(keys as string[]),
              }}
              onRow={(record) => ({
                onClick: (e) => {
                  const target = e.target as HTMLElement;
                  if (target.closest("a, button, input, label, .ant-checkbox-wrapper, .ant-dropdown")) return;
                  navigate(`/dns/${record.id}`);
                },
              })}
              scroll={{ x: "max(100%, 900px)" }}
              size="middle"
              onChange={(_, __, sorter) => {
                const s = Array.isArray(sorter) ? sorter[0] : sorter;
                const map: Record<string, NonNullable<ListZonesParams["sortBy"]>> = {
                  name: "name",
                  expiryState: "expiresAt",
                  recordCount: "recordCount",
                  sync: "lastSyncAt",
                  managedAt: "managedAt",
                };
                if (s && s.columnKey && map[String(s.columnKey)]) {
                  setSortBy(s.order ? map[String(s.columnKey)] : "name");
                  setSortOrder(s.order === "descend" ? "desc" : "asc");
                } else if (s && s.order) {
                  setSortBy("name");
                  setSortOrder(s.order === "descend" ? "desc" : "asc");
                } else {
                  setSortBy("name");
                  setSortOrder("asc");
                }
                setPage(1);
              }}
            />
          )}
        </div>
      </div>

      <ZoneOnboardModal
        initialAccessId={onboardAccessId}
        open={onboardOpen}
        onManaged={() => {
          refreshData();
          loadAccounts();
          refreshSidebar();
        }}
        onOpenChange={setOnboardOpen}
      />

      <DnsSettingsModal open={settingsOpen} onMaintenanceFinished={() => refreshAll()} onOpenChange={setSettingsOpen} onSaved={() => refreshAll()} />
    </div>
  );
};

export default DnsZoneList;
