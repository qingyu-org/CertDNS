import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle, IconChevronDown, IconChevronUp, IconHistory, IconReload, IconUser, IconWorld } from "@tabler/icons-react";
import { useRequest } from "ahooks";
import { Button, Card, DatePicker, Descriptions, Flex, Input, Pagination, Select, Skeleton, Spin, Table, type TableProps, Tag, Typography, theme } from "antd";
import type { Dayjs } from "dayjs";
import { ClientResponseError } from "pocketbase";

import { getDnsErrorMessage, listZoneAudit } from "@/api/dns";
import RecordTypeTag from "@/components/dns/RecordTypeTag";
import { formatDateTime } from "@/components/dns/utils";
import Empty from "@/components/Empty";
import { DNS_AUDIT_ACTIONS, DNS_AUDIT_ACTION_LABEL_KEYS, DNS_SOURCE_LABEL_KEYS, type DnsAuditLog } from "@/domain/dns";
import { useIsMobile } from "@/hooks";

export interface DnsZoneAuditTabProps {
  zoneId: string;
}

interface AuditFilters {
  action: string;
  result: string;
  keyword: string;
  from: string;
  to: string;
}

const actionColor = (action: string): string => {
  if (action.includes("delete") || action.includes("unmanage")) return "error";
  if (action.includes("create") || action.includes("manage")) return "success";
  if (action.startsWith("reminder")) return "warning";
  if (action.startsWith("zone")) return "geekblue";
  if (action.startsWith("record")) return "processing";
  return "default";
};

const DnsZoneAuditTab = ({ zoneId }: DnsZoneAuditTabProps) => {
  const { t } = useTranslation();
  const { token: themeToken } = theme.useToken();
  const isMobile = useIsMobile();

  const [filters, setFilters] = useState<AuditFilters>({ action: "", result: "", keyword: "", from: "", to: "" });
  const [searchInput, setSearchInput] = useState("");
  const [range, setRange] = useState<[Dayjs | null, Dayjs | null] | null>(null);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [rows, setRows] = useState<DnsAuditLog[]>([]);
  const [total, setTotal] = useState(0);
  const [expandedCardKeys, setExpandedCardKeys] = useState<string[]>([]);

  const applyFilter = (patch: Partial<AuditFilters>) => {
    setFilters((prev) => ({ ...prev, ...patch }));
    setPage(1);
  };

  const {
    loading,
    error,
    run: refresh,
  } = useRequest(
    async () => {
      const res = await listZoneAudit(zoneId, {
        action: filters.action || undefined,
        result: filters.result || undefined,
        keyword: filters.keyword || undefined,
        from: filters.from || undefined,
        to: filters.to || undefined,
        page,
        perPage: pageSize,
      });
      setRows(res.items ?? []);
      setTotal(res.totalItems ?? 0);
      return res;
    },
    {
      refreshDeps: [zoneId, filters, page, pageSize],
      onError: (err) => {
        if (err instanceof ClientResponseError && err.isAbort) return;
      },
    }
  );

  const hasActiveFilters = !!(filters.action || filters.result || filters.keyword || filters.from || filters.to);

  const resetFilters = () => {
    setSearchInput("");
    setRange(null);
    setFilters({ action: "", result: "", keyword: "", from: "", to: "" });
    setPage(1);
  };

  const actionLabel = (action: string): string => {
    const key = DNS_AUDIT_ACTION_LABEL_KEYS[action];
    return key ? t(key) : action;
  };

  const sourceLabel = (source: string): string => {
    const key = DNS_SOURCE_LABEL_KEYS[source];
    return key ? t(key) : source || "—";
  };

  const columns: TableProps<DnsAuditLog>["columns"] = [
    {
      key: "occurredAt",
      title: t("dns.audit.time"),
      width: 164,
      render: (_, record) => (
        <Typography.Text className="whitespace-nowrap tabular-nums" type="secondary">
          {formatDateTime(record.occurredAt)}
        </Typography.Text>
      ),
    },
    {
      key: "action",
      title: t("dns.audit.column_action"),
      width: 116,
      render: (_, record) => (
        <Tag variant="filled" color={actionColor(record.action)}>
          {actionLabel(record.action)}
        </Tag>
      ),
    },
    {
      key: "result",
      title: t("dns.audit.result"),
      width: 76,
      render: (_, record) => (
        <Tag variant="filled" color={record.result === "success" ? "success" : "error"}>
          {record.result === "success" ? t("dns.audit.success") : t("dns.audit.failure")}
        </Tag>
      ),
    },
    {
      key: "object",
      title: t("dns.audit.object"),
      width: 210,
      render: (_, record) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          {record.recordName ? (
            <>
              <Flex align="center" gap={6}>
                {record.recordType && <RecordTypeTag type={record.recordType} />}
                <Typography.Text className="min-w-0 font-mono" ellipsis>
                  {record.recordName}
                </Typography.Text>
              </Flex>
              {record.recordValue && (
                <Typography.Text className="font-mono text-xs" ellipsis type="secondary">
                  {record.recordValue}
                </Typography.Text>
              )}
            </>
          ) : (
            <Typography.Text ellipsis>{record.zoneName || record.zoneId || "—"}</Typography.Text>
          )}
        </div>
      ),
    },
    {
      key: "detail",
      title: t("dns.audit.detail"),
      render: (_, record) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          <Typography.Text ellipsis={{ tooltip: record.detail || record.errorMessage }}>{record.detail || "—"}</Typography.Text>
          {record.errorMessage && (
            <Typography.Text ellipsis={{ tooltip: record.errorMessage }} type="danger">
              {record.errorMessage}
            </Typography.Text>
          )}
        </div>
      ),
    },
    {
      key: "actor",
      title: t("dns.audit.actor"),
      width: 170,
      render: (_, record) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          <Typography.Text ellipsis>{record.actorLabel || record.actorType || "—"}</Typography.Text>
          <Typography.Text ellipsis type="secondary">
            {sourceLabel(record.source)}
          </Typography.Text>
        </div>
      ),
    },
  ];

  const auditEmptyContent = loading ? (
    <Skeleton active />
  ) : error ? (
    <Empty
      description={getDnsErrorMessage(error)}
      icon={<IconHistory size={24} />}
      title={t("common.text.nodata_failed")}
      extra={
        <Button icon={<IconReload size="1em" />} onClick={() => refresh()}>
          {t("common.button.reload")}
        </Button>
      }
    />
  ) : hasActiveFilters ? (
    <Empty
      icon={<IconHistory size={24} />}
      title={t("common.text.nodata")}
      description={t("common.text.nodata")}
      extra={<Button onClick={resetFilters}>{t("dns.filter.reset")}</Button>}
    />
  ) : (
    <Empty icon={<IconHistory size={24} />} title={t("dns.audit.empty_title")} description={t("dns.audit.empty_description")} />
  );

  const toggleExpandedCard = (id: string) => {
    setExpandedCardKeys((prev) => (prev.includes(id) ? prev.filter((key) => key !== id) : [...prev, id]));
  };

  const renderMobileAuditCard = (record: DnsAuditLog) => {
    const expanded = expandedCardKeys.includes(record.id);
    return (
      <Card key={record.id} className="overflow-hidden" size="small" styles={{ body: { padding: "12px 14px" } }}>
        <Flex align="flex-start" gap={8} justify="space-between">
          <Flex align="center" className="min-w-0" gap={6} wrap>
            <Tag className="m-0" color={actionColor(record.action)} variant="filled">
              {actionLabel(record.action)}
            </Tag>
            <Tag className="m-0" color={record.result === "success" ? "success" : "error"} variant="filled">
              {record.result === "success" ? t("dns.audit.success") : t("dns.audit.failure")}
            </Tag>
          </Flex>
          <Typography.Text className="shrink-0 text-xs tabular-nums" type="secondary">
            {formatDateTime(record.occurredAt)}
          </Typography.Text>
        </Flex>

        <div className="mt-2 flex flex-col gap-1">
          {record.recordName ? (
            <>
              <Flex align="center" gap={6} wrap>
                {record.recordType && <RecordTypeTag type={record.recordType} />}
                <Typography.Text className="min-w-0 font-mono font-medium break-all">{record.recordName}</Typography.Text>
              </Flex>
              {record.recordValue && (
                <Typography.Text className="block font-mono text-xs break-all" type="secondary">
                  {record.recordValue}
                </Typography.Text>
              )}
            </>
          ) : (
            <Flex align="center" gap={6}>
              <IconWorld className="shrink-0" size={14} style={{ color: themeToken.colorTextTertiary }} />
              <Typography.Text className="min-w-0 font-medium break-all">{record.zoneName || record.zoneId || "—"}</Typography.Text>
            </Flex>
          )}
          {record.detail && (
            <Typography.Text className="block text-xs wrap-break-word" type="secondary">
              {record.detail}
            </Typography.Text>
          )}
        </div>

        {record.errorMessage && (
          <Flex
            align="flex-start"
            className="mt-2 rounded-lg border px-2.5 py-2 text-xs"
            gap={6}
            style={{
              backgroundColor: themeToken.colorErrorBg,
              borderColor: themeToken.colorErrorBorder,
              color: themeToken.colorErrorText,
            }}
          >
            <IconAlertTriangle className="mt-0.5 shrink-0" size={13} />
            <span className="min-w-0 wrap-break-word">{record.errorMessage}</span>
          </Flex>
        )}

        <Flex align="center" className="mt-2 border-t pt-2" gap={8} justify="space-between" style={{ borderColor: themeToken.colorBorderSecondary }}>
          <Flex align="center" className="min-w-0 text-xs" gap={6} style={{ color: themeToken.colorTextSecondary }} wrap>
            <IconUser className="shrink-0" size={13} />
            <span className="truncate">{record.actorLabel || record.actorType || "—"}</span>
            <span>·</span>
            <span>{sourceLabel(record.source)}</span>
          </Flex>
          <Button
            className="shrink-0"
            icon={expanded ? <IconChevronUp size="1em" /> : <IconChevronDown size="1em" />}
            size="small"
            type="text"
            onClick={() => toggleExpandedCard(record.id)}
          >
            {expanded ? t("dns.audit.collapse") : t("dns.audit.expand")}
          </Button>
        </Flex>

        {expanded && (
          <Descriptions className="mt-1" column={1} size="small">
            {record.errorKey && (
              <Descriptions.Item label={t("dns.audit.error")}>
                <Typography.Text className="font-mono" type="danger">
                  {record.errorKey}
                </Typography.Text>
              </Descriptions.Item>
            )}
            <Descriptions.Item label={t("dns.audit.zone")}>{record.zoneName || record.zoneId || "—"}</Descriptions.Item>
            {record.recordId && (
              <Descriptions.Item label={t("dns.audit.record")}>
                <span className="font-mono">{record.recordId}</span>
              </Descriptions.Item>
            )}
            {record.requestId && (
              <Descriptions.Item label={t("dns.audit.request_id")}>
                <span className="font-mono">{record.requestId}</span>
              </Descriptions.Item>
            )}
          </Descriptions>
        )}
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
            placeholder={t("dns.audit.search_placeholder")}
            value={searchInput}
            onChange={(e) => {
              setSearchInput(e.target.value);
              if (e.target.value === "") applyFilter({ keyword: "" });
            }}
            onSearch={(value) => applyFilter({ keyword: value.trim() })}
          />
          <div className="grid grid-cols-2 gap-2 sm:flex sm:flex-wrap sm:items-center">
            <Select
              allowClear
              className="w-full sm:w-40"
              options={DNS_AUDIT_ACTIONS.map((a) => ({ value: a, label: actionLabel(a) }))}
              placeholder={t("dns.audit.all_actions")}
              value={filters.action || undefined}
              onChange={(value) => applyFilter({ action: value ?? "" })}
            />
            <Select
              allowClear
              className="w-full sm:w-32"
              options={[
                { value: "success", label: t("dns.audit.success") },
                { value: "failure", label: t("dns.audit.failure") },
              ]}
              placeholder={t("dns.audit.all_results")}
              value={filters.result || undefined}
              onChange={(value) => applyFilter({ result: value ?? "" })}
            />
            <DatePicker.RangePicker
              allowEmpty={[true, true]}
              className="col-span-2 w-full sm:col-span-1 sm:w-auto"
              showTime
              value={range}
              onChange={(values) => {
                setRange(values as [Dayjs | null, Dayjs | null] | null);
                applyFilter({
                  from: values?.[0]?.toISOString() ?? "",
                  to: values?.[1]?.toISOString() ?? "",
                });
              }}
            />
            {hasActiveFilters && (
              <Button className="col-span-2 w-full sm:col-span-1 sm:w-auto" icon={<IconReload size="1em" />} onClick={resetFilters}>
                {t("dns.filter.reset")}
              </Button>
            )}
          </div>
        </div>
        <Button className="self-end lg:shrink-0" icon={<IconReload size="1.1em" />} loading={loading} onClick={() => refresh()}>
          {t("dns.action.refresh")}
        </Button>
      </div>

      {isMobile ? (
        loading && rows.length === 0 ? (
          <Card size="small">
            <Skeleton active paragraph={{ rows: 4 }} />
          </Card>
        ) : rows.length > 0 ? (
          <>
            <Spin spinning={loading}>
              <div className="flex flex-col gap-2">{rows.map(renderMobileAuditCard)}</div>
            </Spin>
            <Flex justify="center" className="pt-1">
              <Pagination
                current={page}
                pageSize={pageSize}
                total={total}
                showSizeChanger={false}
                showTotal={(count) => t("dns.table.total", { total: count })}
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
            {auditEmptyContent}
          </Card>
        )
      ) : (
        <Table<DnsAuditLog>
          columns={columns}
          dataSource={rows}
          expandable={{
            columnWidth: 40,
            expandedRowRender: (record) => (
              <Descriptions column={1} size="small">
                {record.detail && (
                  <Descriptions.Item label={t("dns.audit.detail")}>
                    <span className="break-all whitespace-pre-wrap">{record.detail}</span>
                  </Descriptions.Item>
                )}
                {record.errorMessage && (
                  <Descriptions.Item label={t("dns.audit.error")}>
                    <Typography.Text className="break-all whitespace-pre-wrap" type="danger">
                      {record.errorMessage}
                    </Typography.Text>
                    {record.errorKey && <Typography.Text type="secondary"> ({record.errorKey})</Typography.Text>}
                  </Descriptions.Item>
                )}
                <Descriptions.Item label={t("dns.audit.actor")}>
                  {record.actorLabel || record.actorType || "—"} · {sourceLabel(record.source)}
                </Descriptions.Item>
                <Descriptions.Item label={t("dns.audit.zone")}>{record.zoneName || record.zoneId || "—"}</Descriptions.Item>
                {record.recordId && (
                  <Descriptions.Item label={t("dns.audit.record")}>
                    <span className="font-mono">{record.recordId}</span>
                  </Descriptions.Item>
                )}
                {record.requestId && (
                  <Descriptions.Item label={t("dns.audit.request_id")}>
                    <span className="font-mono">{record.requestId}</span>
                  </Descriptions.Item>
                )}
              </Descriptions>
            ),
          }}
          loading={loading}
          locale={{ emptyText: auditEmptyContent }}
          pagination={{
            current: page,
            pageSize,
            total,
            showSizeChanger: true,
            showTotal: (count) => t("dns.table.total", { total: count }),
            onChange: (nextPage, nextSize) => {
              setPage(nextPage);
              setPageSize(nextSize);
            },
          }}
          rowKey={(record) => record.id}
          scroll={{ x: "max(100%, 900px)" }}
          size="middle"
          tableLayout="fixed"
        />
      )}
    </div>
  );
};

export default DnsZoneAuditTab;
