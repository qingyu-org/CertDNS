import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconClock, IconDots, IconEdit, IconListDetails, IconPlus, IconRefresh, IconReload, IconRoute, IconTrash } from "@tabler/icons-react";
import { useRequest } from "ahooks";
import {
  Alert,
  App,
  Button,
  Card,
  Checkbox,
  Dropdown,
  Flex,
  Form,
  Input,
  Modal,
  Select,
  Skeleton,
  Space,
  Switch,
  Table,
  type TableProps,
  Tag,
  Tooltip,
  type TooltipProps,
  Typography,
  theme,
} from "antd";

import {
  DnsApiError,
  type DnsRecordBatchOperation,
  type ListRecordsParams,
  batchRecords,
  deleteRecord,
  getZoneLines,
  listRecords,
  setRecordState,
} from "@/api/dns";
import DnsEmptyState from "@/components/dns/DnsEmptyState";
import DnsMobileList from "@/components/dns/DnsMobileList";
import LineSelect from "@/components/dns/LineSelect";
import RecordFormModal from "@/components/dns/RecordFormModal";
import RecordTypeTag from "@/components/dns/RecordTypeTag";
import { defaultRecordTtl, isValidTtl, ttlBounds } from "@/components/dns/ttl";
import TtlInput from "@/components/dns/TtlInput";
import { resolveLineName, syncWarningMessage } from "@/components/dns/utils";
import Tips from "@/components/Tips";
import { type DnsLine, type DnsProviderCapabilities, type DnsRecord, type DnsRecordBatchResult, type DnsZone } from "@/domain/dns";
import { useIsMobile } from "@/hooks";
import { isAbortError, unwrapErrMsg } from "@/utils/error";

export interface DnsZoneRecordsTabProps {
  zone: DnsZone;
  capabilities: DnsProviderCapabilities | null;
  capsLoading: boolean;
  capsError?: string;
  lines: DnsLine[];
  onReloadCaps: () => void;
  onZoneChanged: () => void;
}

interface RecordFilters {
  keyword: string;
  type: string;
  lineId: string;
  status: string;
}

const RECORD_VALUE_PREVIEW_CHARS = 40;

const splitGraphemes = (value: string): string[] => {
  if (typeof Intl !== "undefined" && "Segmenter" in Intl) {
    const segmenter = new Intl.Segmenter(undefined, { granularity: "grapheme" });
    return Array.from(segmenter.segment(value), (part) => part.segment);
  }
  return Array.from(value);
};

const previewRecordValue = (value: string): { text: string; truncated: boolean } => {
  const chars = splitGraphemes(value);
  if (chars.length <= RECORD_VALUE_PREVIEW_CHARS) {
    return { text: value, truncated: false };
  }
  return { text: `${chars.slice(0, RECORD_VALUE_PREVIEW_CHARS).join("")}…`, truncated: true };
};

const recordValueTooltipProps = (value: string): TooltipProps => ({
  mouseEnterDelay: 0.2,
  placement: "topLeft",
  trigger: ["hover", "focus"],
  styles: { root: { maxWidth: "min(560px, calc(100vw - 32px))" } },
  title: <span className="block font-mono text-xs/5 break-all whitespace-pre-wrap">{value}</span>,
});

const RecordValueCell = ({ value }: { value: string }) => {
  const { text, truncated } = previewRecordValue(value);
  const textRef = useRef<HTMLSpanElement>(null);
  const [overflowed, setOverflowed] = useState(false);
  useEffect(() => {
    const el = textRef.current;
    if (!el) return;
    const measure = () => setOverflowed(el.scrollWidth > el.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => observer.disconnect();
  }, [text]);
  const hasPreview = truncated || overflowed;
  const tooltipProps = recordValueTooltipProps(value);
  const valueNode = (
    <Typography.Text
      aria-label={value}
      className="flex max-w-full min-w-0 items-center gap-1 rounded-sm font-mono text-xs focus-visible:outline-2 focus-visible:outline-offset-2"
      copyable={{ text: value }}
      styles={{ actions: { flexShrink: 0 } }}
      tabIndex={hasPreview ? 0 : undefined}
    >
      <span ref={textRef} className="min-w-0 flex-1 truncate">
        {text}
      </span>
    </Typography.Text>
  );
  return (
    <Tooltip {...tooltipProps} disabled={!hasPreview}>
      {valueNode}
    </Tooltip>
  );
};

const DnsZoneRecordsTab = ({ zone, capabilities, capsLoading, capsError, lines, onReloadCaps, onZoneChanged }: DnsZoneRecordsTabProps) => {
  const { t } = useTranslation();
  const { message, modal, notification } = App.useApp();
  const { token: themeToken } = theme.useToken();
  const isMobile = useIsMobile();

  const [filters, setFilters] = useState<RecordFilters>({ keyword: "", type: "", lineId: "", status: "" });
  const [searchInput, setSearchInput] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [sortBy, setSortBy] = useState<ListRecordsParams["sortBy"]>("name");
  const [sortOrder, setSortOrder] = useState<"asc" | "desc">("asc");
  const [rows, setRows] = useState<DnsRecord[]>([]);
  const [total, setTotal] = useState(0);
  const [selectedRowKeys, setSelectedRowKeys] = useState<string[]>([]);
  const [formOpen, setFormOpen] = useState(false);
  const [editingRecord, setEditingRecord] = useState<DnsRecord | null>(null);
  const [togglingId, setTogglingId] = useState<string>("");
  const [batchBusy, setBatchBusy] = useState(false);
  const [ttlModalOpen, setTtlModalOpen] = useState(false);
  const [ttlValue, setTtlValue] = useState<number | null>(null);
  const [liveLines, setLiveLines] = useState<DnsLine[] | null>(null);
  const [linesLoading, setLinesLoading] = useState(false);
  const linesPromiseRef = useRef<Promise<void> | null>(null);
  const linesLoadedRef = useRef(false);
  const linesRequestIdRef = useRef(0);
  const recordLines = liveLines ?? lines;

  useEffect(() => {
    linesRequestIdRef.current += 1;
    linesPromiseRef.current = null;
    linesLoadedRef.current = false;
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setLiveLines(null);
  }, [zone.id]);

  const sameLineList = (a: DnsLine[], b: DnsLine[]) =>
    a.length === b.length &&
    a.every((line, index) => line.id === b[index].id && line.name === b[index].name && (line.parent ?? "") === (b[index].parent ?? ""));

  const ensureRecordLines = (): Promise<void> => {
    if (!capabilities?.supportsLine) return Promise.resolve();
    if (linesLoadedRef.current) return Promise.resolve();
    if (!linesPromiseRef.current) {
      const requestId = ++linesRequestIdRef.current;
      setLinesLoading(true);
      const promise = getZoneLines(zone.id)
        .then((fetched) => {
          if (linesRequestIdRef.current !== requestId) return;
          if (fetched.length > 0) {
            setLiveLines(fetched);
            // Cache only a response that differs from the static fallback so a
            // later open can retry the live provider lookup after a failure.
            linesLoadedRef.current = !sameLineList(fetched, lines);
          }
        })
        .catch(() => {
          if (linesRequestIdRef.current === requestId) linesLoadedRef.current = false;
        })
        .finally(() => {
          if (linesRequestIdRef.current !== requestId) return;
          setLinesLoading(false);
          linesPromiseRef.current = null;
        });
      linesPromiseRef.current = promise;
    }
    return linesPromiseRef.current;
  };

  const handleReloadCaps = () => {
    linesRequestIdRef.current += 1;
    linesPromiseRef.current = null;
    linesLoadedRef.current = false;
    setLiveLines(null);
    setLinesLoading(false);
    onReloadCaps();
  };

  const {
    loading,
    error,
    run: refresh,
  } = useRequest(
    async () => {
      const res = await listRecords(zone.id, {
        keyword: filters.keyword || undefined,
        type: filters.type || undefined,
        lineId: filters.lineId || undefined,
        status: filters.status || undefined,
        page,
        perPage: pageSize,
        sortBy,
        sortOrder,
      });
      setRows(res.items ?? []);
      setTotal(res.totalItems ?? 0);
      return res;
    },
    {
      refreshDeps: [zone.id, filters, page, pageSize, sortBy, sortOrder],
      onError: (err) => {
        if (isAbortError(err)) return;
      },
    }
  );

  const reload = () => {
    setSelectedRowKeys([]);
    refresh();
    onZoneChanged();
  };

  const selectedRecords = useMemo(() => rows.filter((row) => selectedRowKeys.includes(row.id)), [rows, selectedRowKeys]);
  const selectedEditableRecords = useMemo(() => selectedRecords.filter((row) => !row.readOnly), [selectedRecords]);

  const editableSelectedCount = selectedEditableRecords.length;
  const proxiedAutoTtlCount = useMemo(
    () => (capabilities?.supportsProxied && capabilities.supportsAutoTtl ? selectedEditableRecords.filter((record) => record.proxied).length : 0),
    [selectedEditableRecords, capabilities]
  );
  const allSelectedProxiedAuto = editableSelectedCount > 0 && proxiedAutoTtlCount === editableSelectedCount;
  const manualTtlTargetCount = Math.max(0, editableSelectedCount - proxiedAutoTtlCount);

  const handleSearch = (value: string) => {
    setFilters((prev) => ({ ...prev, keyword: value.trim() }));
    setSelectedRowKeys([]);
    setPage(1);
  };

  const applyFilter = (patch: Partial<RecordFilters>) => {
    setFilters((prev) => ({ ...prev, ...patch }));
    setSelectedRowKeys([]);
    setPage(1);
  };

  const hasActiveFilters = !!(filters.keyword || filters.type || filters.lineId || filters.status);

  const resetFilters = () => {
    setSearchInput("");
    setFilters({ keyword: "", type: "", lineId: "", status: "" });
    setSelectedRowKeys([]);
    setPage(1);
  };

  const openRecordForm = async (record: DnsRecord | null) => {
    await ensureRecordLines();
    setEditingRecord(record);
    setFormOpen(true);
  };

  const openCreateModal = () => {
    void openRecordForm(null);
  };

  const openEditModal = (record: DnsRecord) => {
    void openRecordForm(record);
  };

  const notifyBatchResult = (res: DnsRecordBatchResult, successTitle: string) => {
    const syncNote = syncWarningMessage(t, res.syncWarning);
    if (res.failed > 0) {
      const failedItems = res.items.filter((i) => !i.success);
      notification.warning({
        title: t("common.text.operation_failed"),
        description: (
          <div className="flex flex-col gap-1">
            <span>{t("dns.records.batch_result", { succeeded: res.succeeded, failed: res.failed })}</span>
            {failedItems.slice(0, 3).map((item, idx) => (
              <span key={`${item.recordId}-${idx}`} className="text-xs">
                {item.name || item.recordId}: {item.message || item.errorKey}
              </span>
            ))}
            {syncNote && <span className="text-xs">{syncNote}</span>}
          </div>
        ),
      });
    } else if (res.syncWarning) {
      message.warning(syncNote);
    } else {
      message.success(successTitle);
    }
  };

  const executeBatch = async (operation: DnsRecordBatchOperation, ttl?: number | null) => {
    if (selectedEditableRecords.length === 0 || batchBusy) return;
    setBatchBusy(true);
    try {
      const res = await batchRecords(zone.id, {
        operation,
        targets: selectedEditableRecords.map((r) => ({ recordId: r.id, expectedFingerprint: r.fingerprint })),
        ttl: ttl ?? null,
      });
      notifyBatchResult(res, t("dns.records.batch_result", { succeeded: res.succeeded, failed: res.failed }));
      setSelectedRowKeys([]);
      setTtlModalOpen(false);
      reload();
    } catch (err) {
      if (err instanceof DnsApiError && err.key === "DNS_RECORD_CONFLICT") {
        message.warning(t("dns.records.conflict"));
        setSelectedRowKeys([]);
        reload();
      } else {
        notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
      }
    } finally {
      setBatchBusy(false);
    }
  };

  const confirmBatchDelete = () => {
    if (editableSelectedCount === 0) return;
    modal.confirm({
      title: t("dns.records.confirm_batch_delete_title"),
      content: t("dns.records.confirm_batch_delete_content", { num: editableSelectedCount }),
      okText: t("common.button.confirm"),
      okButtonProps: { danger: true },
      onOk: () => executeBatch("delete"),
    });
  };

  const confirmDelete = (record: DnsRecord) => {
    if (record.readOnly) return;
    modal.confirm({
      title: t("dns.records.confirm_delete_title"),
      content: t("dns.records.confirm_delete_content", { name: record.fqdn }),
      okText: t("common.button.confirm"),
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          const res = await deleteRecord(zone.id, record.id, record.fingerprint);
          if (res.syncWarning) {
            message.warning(syncWarningMessage(t, res.syncWarning));
          } else {
            message.success(t("dns.records.delete_succeeded"));
          }
          reload();
        } catch (err) {
          if (err instanceof DnsApiError && err.key === "DNS_RECORD_CONFLICT") {
            message.warning(t("dns.records.conflict"));
            reload();
            return;
          }
          notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
          throw err;
        }
      },
    });
  };

  const handleToggle = async (record: DnsRecord, enabled: boolean) => {
    if (togglingId || record.readOnly) return;
    setTogglingId(record.id);
    try {
      const updated = await setRecordState(zone.id, record.id, enabled, record.fingerprint);
      if (updated.syncWarning) {
        message.warning(syncWarningMessage(t, updated.syncWarning));
      } else {
        message.success(t("common.text.operation_succeeded"));
      }
      reload();
    } catch (err) {
      if (err instanceof DnsApiError && err.key === "DNS_RECORD_CONFLICT") {
        message.warning(t("dns.records.conflict"));
        reload();
      } else {
        notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
      }
    } finally {
      setTogglingId("");
    }
  };

  const openTtlModal = () => {
    setTtlValue(capabilities ? defaultRecordTtl(capabilities) : 600);
    setTtlModalOpen(true);
  };

  const submitTtl = async () => {
    if (!capabilities || !isValidTtl(capabilities, ttlValue)) {
      message.warning(t("dns.records.ttl_required"));
      return;
    }
    await executeBatch("set_ttl", Number(ttlValue));
  };

  const renderValue = (record: DnsRecord): string => {
    if (record.type === "MX") {
      return `${record.priority ?? 10} ${record.value}`;
    }
    if (record.type === "SRV") {
      return `${record.priority ?? 0} ${record.weight ?? 0} ${record.port ?? 0} ${record.value}`;
    }
    return record.value;
  };

  const renderRecordActions = (record: DnsRecord) =>
    record.readOnly ? (
      <Tooltip title={t("dns.records.readonly_tip")}>
        <Button disabled icon={<IconEdit size="1.1em" />} type="text" />
      </Tooltip>
    ) : (
      <Dropdown
        menu={{
          items: [
            {
              key: "edit",
              icon: <IconEdit size="1em" />,
              label: t("common.button.edit"),
              onClick: () => openEditModal(record),
            },
            {
              key: "delete",
              danger: true,
              icon: <IconTrash size="1em" />,
              label: t("common.button.delete"),
              onClick: () => confirmDelete(record),
            },
          ],
        }}
        trigger={["click"]}
      >
        <Button icon={<IconDots size="1.25em" />} type="text" />
      </Dropdown>
    );

  const showLine = !!capabilities?.supportsLine;
  const showRemark = !!capabilities?.supportsRemark;
  const canNativeToggle = !!capabilities?.supportsNativeToggle;

  const columns: TableProps<DnsRecord>["columns"] = [
    {
      key: "name",
      title: t("dns.table.name"),
      sorter: true,
      sortOrder: sortBy === "name" ? (sortOrder === "asc" ? "ascend" : "descend") : undefined,
      width: 176,
      render: (_, record) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          <Flex align="center" gap={6} wrap>
            <Typography.Text className="font-mono font-medium">{record.name || "@"}</Typography.Text>
            {record.readOnly && (
              <Tooltip title={record.readOnlyReason || t("dns.records.readonly_reason_default")}>
                <Tag variant="filled" color="default" className="m-0">
                  {t("dns.table.readonly")}
                </Tag>
              </Tooltip>
            )}
          </Flex>
          <Typography.Text className="text-xs" ellipsis type="secondary">
            {record.fqdn}
          </Typography.Text>
        </div>
      ),
    },
    {
      key: "type",
      title: t("dns.table.type"),
      sorter: true,
      sortOrder: sortBy === "type" ? (sortOrder === "asc" ? "ascend" : "descend") : undefined,
      width: 144,
      render: (_, record) => (
        <Flex align="center" gap={6} wrap>
          <RecordTypeTag type={record.type} />
          {capabilities?.supportsProxied && record.proxiable && (
            <Tag variant="filled" className="m-0" color={record.proxied ? "warning" : "default"}>
              {record.proxied ? t("dns.records.proxied") : t("dns.records.dns_only")}
            </Tag>
          )}
        </Flex>
      ),
    },
    {
      key: "value",
      title: t("dns.table.value"),
      sorter: true,
      sortOrder: sortBy === "value" ? (sortOrder === "asc" ? "ascend" : "descend") : undefined,
      width: 312,
      render: (_, record) => <RecordValueCell value={renderValue(record)} />,
    },
  ];

  if (showLine) {
    columns.push({
      key: "line",
      title: t("dns.table.line"),
      width: 120,
      render: (_, record) => (
        <Tooltip title={record.lineId}>
          <Flex align="center" className="min-w-0" gap={4}>
            <IconRoute className="shrink-0" size={13} style={{ color: themeToken.colorTextTertiary }} />
            <Typography.Text ellipsis>{resolveLineName(record.lineId, record.lineName, recordLines)}</Typography.Text>
          </Flex>
        </Tooltip>
      ),
    });
  }

  columns.push(
    {
      key: "ttl",
      title: t("dns.table.ttl"),
      sorter: true,
      sortOrder: sortBy === "ttl" ? (sortOrder === "asc" ? "ascend" : "descend") : undefined,
      width: 68,
      align: "right",
      render: (_, record) =>
        record.ttl === 1 && capabilities?.supportsAutoTtl ? (
          <Tooltip title={t("dns.records.ttl_auto_hint")}>
            <Tag variant="filled">{t("dns.table.autottl")}</Tag>
          </Tooltip>
        ) : (
          <Typography.Text className="tabular-nums">{record.ttl}</Typography.Text>
        ),
    },
    {
      key: "status",
      title: t("dns.table.status"),
      width: 90,
      render: (_, record) => {
        if (record.readOnly) {
          return (
            <Tooltip title={record.readOnlyReason || t("dns.records.readonly_reason_default")}>
              <Tag variant="filled">{t("dns.table.readonly")}</Tag>
            </Tooltip>
          );
        }
        if (canNativeToggle) {
          return (
            <Switch
              checked={record.enabled}
              checkedChildren={t("dns.table.enabled")}
              loading={togglingId === record.id}
              size="small"
              unCheckedChildren={t("dns.table.disabled")}
              onChange={(checked) => handleToggle(record, checked)}
            />
          );
        }
        return (
          <Tag variant="filled" color={record.enabled ? "success" : "default"}>
            {record.enabled ? t("dns.table.enabled") : t("dns.table.disabled")}
          </Tag>
        );
      },
    }
  );

  if (showRemark) {
    columns.push({
      key: "remark",
      title: t("dns.table.remark"),
      width: 102,
      render: (_, record) =>
        record.remark ? (
          <Typography.Text ellipsis={{ tooltip: record.remark }}>{record.remark}</Typography.Text>
        ) : (
          <Typography.Text type="secondary">—</Typography.Text>
        ),
    });
  }

  columns.push({
    key: "$action",
    title: t("dns.table.actions"),
    align: "end",
    fixed: "right",
    width: 48,
    render: (_, record) => renderRecordActions(record),
    onCell: () => ({
      onClick: (e) => e.stopPropagation(),
    }),
  });

  if (capsLoading) {
    return <Skeleton active paragraph={{ rows: 6 }} />;
  }
  if (capsError || !capabilities) {
    return (
      <Alert
        showIcon
        description={capsError || t("dns.records.load_caps_failed")}
        title={t("dns.records.load_caps_failed")}
        type="error"
        action={
          <Button icon={<IconReload size="1em" />} size="small" onClick={handleReloadCaps}>
            {t("common.button.reload")}
          </Button>
        }
      />
    );
  }

  const recordSortOptions = [
    { value: "name:asc", label: `${t("dns.table.name")} ↑` },
    { value: "name:desc", label: `${t("dns.table.name")} ↓` },
    { value: "type:asc", label: `${t("dns.table.type")} ↑` },
    { value: "type:desc", label: `${t("dns.table.type")} ↓` },
    { value: "value:asc", label: `${t("dns.table.value")} ↑` },
    { value: "value:desc", label: `${t("dns.table.value")} ↓` },
    { value: "ttl:asc", label: `${t("dns.table.ttl")} ↑` },
    { value: "ttl:desc", label: `${t("dns.table.ttl")} ↓` },
  ];
  const sortValue = `${sortBy}:${sortOrder}`;

  const recordsEmptyContent = (
    <DnsEmptyState
      description={t("dns.records.empty_description")}
      error={error}
      extra={
        <Button icon={<IconPlus size="1em" />} type="primary" onClick={openCreateModal}>
          {t("dns.action.add_record")}
        </Button>
      }
      filtered={hasActiveFilters}
      icon={<IconListDetails size={24} />}
      loading={loading}
      title={t("dns.records.empty_title")}
      onReset={resetFilters}
      onRetry={() => refresh()}
    />
  );

  const toggleRecordSelection = (id: string, checked: boolean) => {
    setSelectedRowKeys((prev) => (checked ? (prev.includes(id) ? prev : [...prev, id]) : prev.filter((key) => key !== id)));
  };

  const renderMobileRecordCard = (record: DnsRecord) => {
    const displayValue = renderValue(record);
    return (
      <Card key={record.id} className="overflow-hidden" size="small" styles={{ body: { padding: "12px 14px" } }}>
        <div className="flex items-start gap-3">
          <Checkbox
            checked={selectedRowKeys.includes(record.id)}
            className="mt-0.5"
            disabled={record.readOnly}
            onChange={(e) => toggleRecordSelection(record.id, e.target.checked)}
          />
          <div className="min-w-0 flex-1">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0 flex-1">
                <Flex align="center" gap={6} wrap>
                  <RecordTypeTag type={record.type} />
                  <Typography.Text className="min-w-0 font-mono text-[15px]/5 font-semibold" ellipsis>
                    {record.name || "@"}
                  </Typography.Text>
                  {record.readOnly && (
                    <Tooltip title={record.readOnlyReason || t("dns.records.readonly_reason_default")}>
                      <Tag className="m-0" color="default" variant="filled">
                        {t("dns.table.readonly")}
                      </Tag>
                    </Tooltip>
                  )}
                </Flex>
                <Typography.Text className="mt-0.5 block truncate font-mono text-xs" type="secondary">
                  {record.fqdn}
                </Typography.Text>
              </div>
              <div className="-mt-0.5 -mr-1 shrink-0">{renderRecordActions(record)}</div>
            </div>

            <div
              className="mt-2.5 rounded-lg border px-3 py-2"
              style={{ backgroundColor: themeToken.colorFillQuaternary, borderColor: themeToken.colorBorderSecondary }}
            >
              <Typography.Text className="block font-mono text-xs/5 break-all" copyable={{ text: displayValue }}>
                {displayValue}
              </Typography.Text>
            </div>

            <Flex wrap gap={6} className="mt-2.5" align="center">
              {record.ttl === 1 && capabilities?.supportsAutoTtl ? (
                <Tooltip title={t("dns.records.ttl_auto_hint")}>
                  <Tag className="m-0 inline-flex items-center gap-1" variant="filled">
                    <IconClock size={12} />
                    {t("dns.table.autottl")}
                  </Tag>
                </Tooltip>
              ) : (
                <Tag className="m-0 inline-flex items-center gap-1" variant="filled">
                  <IconClock size={12} />
                  {t("dns.table.ttl")} {record.ttl}
                </Tag>
              )}
              {showLine && (record.lineName || record.lineId) && (
                <Tooltip title={record.lineId}>
                  <Tag className="m-0 inline-flex items-center gap-1" variant="filled">
                    <IconRoute size={12} />
                    {resolveLineName(record.lineId, record.lineName, recordLines)}
                  </Tag>
                </Tooltip>
              )}
              {capabilities?.supportsProxied && record.proxiable && (
                <Tag className="m-0" color={record.proxied ? "warning" : "default"} variant="filled">
                  {record.proxied ? t("dns.records.proxied") : t("dns.records.dns_only")}
                </Tag>
              )}
              {!record.readOnly &&
                (canNativeToggle ? (
                  <Switch
                    checked={record.enabled}
                    checkedChildren={t("dns.table.enabled")}
                    loading={togglingId === record.id}
                    size="small"
                    unCheckedChildren={t("dns.table.disabled")}
                    onChange={(checked) => handleToggle(record, checked)}
                  />
                ) : (
                  <Tag className="m-0" color={record.enabled ? "success" : "default"} variant="filled">
                    {record.enabled ? t("dns.table.enabled") : t("dns.table.disabled")}
                  </Tag>
                ))}
            </Flex>

            {record.remark && (
              <Typography.Text
                className="mt-2.5 block border-t pt-2 text-xs wrap-break-word"
                style={{ borderColor: themeToken.colorBorderSecondary }}
                type="secondary"
              >
                {record.remark}
              </Typography.Text>
            )}
          </div>
        </div>
      </Card>
    );
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-2 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
          <Input.Search
            allowClear
            className="w-full sm:w-64"
            placeholder={t("dns.records.search_placeholder")}
            value={searchInput}
            onChange={(e) => {
              setSearchInput(e.target.value);
              if (e.target.value === "") applyFilter({ keyword: "" });
            }}
            onSearch={handleSearch}
          />
          <div className="grid grid-cols-2 gap-2 sm:flex sm:flex-wrap sm:items-center">
            <Select
              allowClear
              className="w-full sm:w-32"
              options={(capabilities.recordTypes ?? []).map((v) => ({ value: v, label: v }))}
              placeholder={t("dns.records.all_types")}
              value={filters.type || undefined}
              onChange={(value) => applyFilter({ type: value ?? "" })}
            />
            {showLine && (
              <LineSelect
                allowClear
                aria-label={t("dns.records.all_lines")}
                className="w-full sm:w-44"
                lines={recordLines}
                loading={linesLoading}
                placeholder={t("dns.records.all_lines")}
                value={filters.lineId || undefined}
                onChange={(value) => applyFilter({ lineId: value ?? "" })}
                onOpenChange={(open) => {
                  if (open) void ensureRecordLines();
                }}
              />
            )}
            <Select
              allowClear
              className="w-full sm:w-32"
              options={[
                { value: "enabled", label: t("dns.table.enabled") },
                { value: "disabled", label: t("dns.table.disabled") },
              ]}
              placeholder={t("dns.records.all_status")}
              value={filters.status || undefined}
              onChange={(value) => applyFilter({ status: value ?? "" })}
            />
            {isMobile && (
              <Select
                aria-label={t("dns.table.sort")}
                className="col-span-2 w-full sm:col-span-1"
                options={recordSortOptions}
                value={sortValue}
                onChange={(value) => {
                  const [nextBy, nextOrder] = value.split(":");
                  setSortBy(nextBy);
                  setSortOrder(nextOrder === "desc" ? "desc" : "asc");
                  setSelectedRowKeys([]);
                  setPage(1);
                }}
              />
            )}
            {hasActiveFilters && (
              <Button className="col-span-2 w-full sm:col-span-1 sm:w-auto" icon={<IconReload size="1em" />} onClick={resetFilters}>
                {t("dns.filter.reset")}
              </Button>
            )}
          </div>
        </div>
        <Flex gap={8} wrap className="shrink-0">
          <Button className="flex-1 sm:flex-none" icon={<IconRefresh size="1em" />} loading={loading} onClick={reload}>
            {t("dns.action.refresh")}
          </Button>
          <Button className="flex-1 sm:flex-none" icon={<IconPlus size="1em" />} type="primary" onClick={openCreateModal}>
            {t("dns.action.add_record")}
          </Button>
        </Flex>
      </div>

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
            {canNativeToggle && (
              <>
                <Button disabled={batchBusy || editableSelectedCount === 0} loading={batchBusy} size="small" onClick={() => executeBatch("enable")}>
                  {t("dns.batch.enable")}
                </Button>
                <Button disabled={batchBusy || editableSelectedCount === 0} loading={batchBusy} size="small" onClick={() => executeBatch("disable")}>
                  {t("dns.batch.disable")}
                </Button>
              </>
            )}
            <Button disabled={batchBusy || editableSelectedCount === 0} size="small" onClick={openTtlModal}>
              {t("dns.batch.set_ttl")}
            </Button>
            <Button danger disabled={batchBusy || editableSelectedCount === 0} size="small" onClick={confirmBatchDelete}>
              {t("dns.batch.delete")}
            </Button>
          </Space>
        </Flex>
      )}

      {!canNativeToggle && !recordHasReadOnlyOnly(rows) && <Tips message={t("dns.records.native_toggle_unsupported")} />}

      {isMobile ? (
        <DnsMobileList
          empty={recordsEmptyContent}
          getKey={(record) => record.id}
          items={rows}
          loading={loading}
          pagination={{
            current: page,
            pageSize,
            total,
            onChange: (nextPage, nextSize) => {
              setSelectedRowKeys([]);
              setPage(nextPage);
              setPageSize(nextSize);
            },
          }}
          renderItem={renderMobileRecordCard}
        />
      ) : (
        <Table<DnsRecord>
          columns={columns}
          dataSource={rows}
          loading={loading}
          locale={{ emptyText: recordsEmptyContent }}
          pagination={{
            current: page,
            pageSize,
            total,
            showSizeChanger: true,
            showTotal: (count) => t("dns.table.total", { total: count }),
            onChange: (nextPage, nextSize) => {
              setSelectedRowKeys([]);
              setPage(nextPage);
              setPageSize(nextSize);
            },
          }}
          rowKey={(record) => record.id}
          rowSelection={{
            columnWidth: 32,
            selectedRowKeys,
            onChange: (keys) => setSelectedRowKeys(keys as string[]),
            getCheckboxProps: (record) => ({ disabled: record.readOnly }),
          }}
          scroll={{ x: "max(100%, 976px)" }}
          size="middle"
          onChange={(_, __, sorter) => {
            const s = Array.isArray(sorter) ? sorter[0] : sorter;
            const map: Record<string, NonNullable<ListRecordsParams["sortBy"]>> = {
              name: "name",
              type: "type",
              value: "value",
              ttl: "ttl",
            };
            if (s && s.columnKey && map[String(s.columnKey)]) {
              setSortBy(s.order ? map[String(s.columnKey)] : "name");
              setSortOrder(s.order === "descend" ? "desc" : "asc");
            } else {
              setSortBy("name");
              setSortOrder("asc");
            }
            setSelectedRowKeys([]);
            setPage(1);
          }}
        />
      )}

      <RecordFormModal
        capabilities={capabilities}
        lines={recordLines}
        linesLoading={linesLoading}
        open={formOpen}
        record={editingRecord}
        zone={zone}
        onOpenChange={(next) => {
          setFormOpen(next);
          if (!next) setEditingRecord(null);
        }}
        onSubmitted={() => {
          setSelectedRowKeys([]);
          reload();
        }}
      />

      <Modal
        destroyOnHidden
        okButtonProps={{ loading: batchBusy }}
        okText={t("common.button.ok")}
        open={ttlModalOpen}
        title={t("dns.records.ttl_title")}
        onCancel={() => {
          if (!batchBusy) setTtlModalOpen(false);
        }}
        onOk={submitTtl}
      >
        <div className="flex flex-col gap-3 py-2">
          <Typography.Text>{t("dns.records.ttl_hint", { num: editableSelectedCount })}</Typography.Text>
          {allSelectedProxiedAuto ? (
            <Typography.Text type="secondary">{t("dns.records.ttl_proxied_all_hint")}</Typography.Text>
          ) : (
            proxiedAutoTtlCount > 0 &&
            ttlValue !== 1 && (
              <Typography.Text type="secondary">{t("dns.records.ttl_proxied_hint", { num: proxiedAutoTtlCount, rest: manualTtlTargetCount })}</Typography.Text>
            )
          )}
          {capabilities && (
            <Form layout="vertical">
              <Form.Item
                extra={capabilities.supportsAutoTtl ? t("dns.form.ttl_help_auto", ttlBounds(capabilities)) : t("dns.form.ttl_help", ttlBounds(capabilities))}
                label={t("dns.records.ttl_label")}
                required
                style={{ marginBottom: 0 }}
              >
                <TtlInput capabilities={capabilities} lockedAuto={allSelectedProxiedAuto} value={ttlValue} onChange={(value) => setTtlValue(value)} />
              </Form.Item>
            </Form>
          )}
        </div>
      </Modal>
    </div>
  );
};

const recordHasReadOnlyOnly = (rows: DnsRecord[]): boolean => rows.length > 0 && rows.every((r) => r.readOnly);

export default DnsZoneRecordsTab;
