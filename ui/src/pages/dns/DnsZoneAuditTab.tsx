import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconHistory, IconReload } from "@tabler/icons-react";
import { useRequest } from "ahooks";
import { Button, DatePicker, Descriptions, Flex, Input, Select, Skeleton, Table, type TableProps, Tag, Typography } from "antd";
import type { Dayjs } from "dayjs";
import { ClientResponseError } from "pocketbase";

import { getDnsErrorMessage, listZoneAudit } from "@/api/dns";
import { formatDateTime } from "@/components/dns/utils";
import Empty from "@/components/Empty";
import { DNS_AUDIT_ACTIONS, DNS_AUDIT_ACTION_LABEL_KEYS, DNS_SOURCE_LABEL_KEYS, type DnsAuditLog } from "@/domain/dns";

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

  const [filters, setFilters] = useState<AuditFilters>({ action: "", result: "", keyword: "", from: "", to: "" });
  const [searchInput, setSearchInput] = useState("");
  const [range, setRange] = useState<[Dayjs | null, Dayjs | null] | null>(null);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [rows, setRows] = useState<DnsAuditLog[]>([]);
  const [total, setTotal] = useState(0);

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
      width: 170,
      render: (_, record) => <Typography.Text type="secondary">{formatDateTime(record.occurredAt)}</Typography.Text>,
    },
    {
      key: "action",
      title: t("dns.audit.column_action"),
      width: 140,
      render: (_, record) => (
        <Tag bordered={false} color={actionColor(record.action)}>
          {actionLabel(record.action)}
        </Tag>
      ),
    },
    {
      key: "result",
      title: t("dns.audit.result"),
      width: 90,
      render: (_, record) => (
        <Tag bordered={false} color={record.result === "success" ? "success" : "error"}>
          {record.result === "success" ? t("dns.audit.success") : t("dns.audit.failure")}
        </Tag>
      ),
    },
    {
      key: "object",
      title: t("dns.audit.object"),
      width: 220,
      render: (_, record) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          {record.recordName ? (
            <>
              <Flex align="center" gap={6}>
                {record.recordType && (
                  <Tag className="m-0 font-mono" color="processing">
                    {record.recordType}
                  </Tag>
                )}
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
      width: 160,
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

  return (
    <div className="flex flex-col gap-3">
      <Flex align="center" gap={8} justify="space-between" wrap>
        <Flex align="center" gap={8} wrap className="min-w-0 flex-1">
          <Input.Search
            allowClear
            className="w-full shrink-0 sm:w-64"
            placeholder={t("dns.audit.search_placeholder")}
            value={searchInput}
            onChange={(e) => {
              setSearchInput(e.target.value);
              if (e.target.value === "") applyFilter({ keyword: "" });
            }}
            onSearch={(value) => applyFilter({ keyword: value.trim() })}
          />
          <Select
            allowClear
            className="w-40"
            options={DNS_AUDIT_ACTIONS.map((a) => ({ value: a, label: actionLabel(a) }))}
            placeholder={t("dns.audit.all_actions")}
            value={filters.action || undefined}
            onChange={(value) => applyFilter({ action: value ?? "" })}
          />
          <Select
            allowClear
            className="w-32"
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
            className="w-full sm:w-auto"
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
            <Button icon={<IconReload size="1em" />} onClick={resetFilters}>
              {t("dns.filter.reset")}
            </Button>
          )}
        </Flex>
        <Button icon={<IconReload size="1.1em" />} loading={loading} onClick={() => refresh()}>
          {t("dns.action.refresh")}
        </Button>
      </Flex>

      <Table<DnsAuditLog>
        columns={columns}
        dataSource={rows}
        expandable={{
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
        locale={{
          emptyText: loading ? (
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
          ),
        }}
        pagination={{
          current: page,
          pageSize,
          total,
          showSizeChanger: true,
          showTotal: (count) => `${count}`,
          onChange: (nextPage, nextSize) => {
            setPage(nextPage);
            setPageSize(nextSize);
          },
        }}
        rowKey={(record) => record.id}
        scroll={{ x: "max(100%, 1000px)" }}
        size="middle"
      />
    </div>
  );
};

export default DnsZoneAuditTab;
