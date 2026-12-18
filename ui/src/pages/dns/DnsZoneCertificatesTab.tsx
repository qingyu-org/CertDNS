import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { IconBuildingBank, IconCalendar, IconCertificate, IconExternalLink, IconPlus, IconReload, IconWorld } from "@tabler/icons-react";
import { useRequest } from "ahooks";
import { Button, Card, Flex, Skeleton, Spin, Table, type TableProps, Tag, Typography, theme } from "antd";
import dayjs from "dayjs";
import { ClientResponseError } from "pocketbase";

import { getDnsErrorMessage, getZoneCertificates } from "@/api/dns";
import { formatDate } from "@/components/dns/utils";
import Empty from "@/components/Empty";
import { type DnsRelatedCertificate } from "@/domain/dns";
import { useIsMobile } from "@/hooks";

export interface DnsZoneCertificatesTabProps {
  zoneId: string;
}

const DnsZoneCertificatesTab = ({ zoneId }: DnsZoneCertificatesTabProps) => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { token: themeToken } = theme.useToken();
  const isMobile = useIsMobile();

  const {
    data,
    loading,
    error,
    run: refresh,
  } = useRequest(() => getZoneCertificates(zoneId), {
    refreshDeps: [zoneId],
    onError: (err) => {
      if (err instanceof ClientResponseError && err.isAbort) return;
    },
  });
  const rows = data ?? [];

  const validityState = (record: DnsRelatedCertificate): { color: string; label: string } => {
    if (record.isRevoked) return { color: "default", label: t("dns.certificates.revoked") };
    if (!record.validityNotAfter) return { color: "default", label: "—" };
    const expires = dayjs(record.validityNotAfter);
    if (expires.isBefore(dayjs())) return { color: "error", label: t("dns.certificates.expired") };
    if (expires.diff(dayjs(), "day") <= 30) return { color: "warning", label: t("dns.certificates.expiring_soon") };
    return { color: "success", label: t("dns.certificates.valid") };
  };

  const columns: TableProps<DnsRelatedCertificate>["columns"] = [
    {
      key: "subjectName",
      title: t("dns.certificates.subject"),
      width: 240,
      render: (_, record) => (
        <div className="flex min-w-0 flex-col gap-1">
          <Typography.Text className="font-medium" ellipsis>
            {record.subjectName || "—"}
          </Typography.Text>
          {record.subjectAltNames && record.subjectAltNames.length > 0 && (
            <Typography.Text className="text-xs" ellipsis={{ tooltip: record.subjectAltNames.join("; ") }} type="secondary">
              {record.subjectAltNames.join("; ")}
            </Typography.Text>
          )}
        </div>
      ),
    },
    {
      key: "matchedNames",
      title: t("dns.certificates.matched"),
      width: 220,
      render: (_, record) => (
        <Flex gap={4} wrap>
          {record.matchedNames.map((name) => (
            <Tag key={name} className="m-0 font-mono" color="processing" variant="filled">
              {name}
            </Tag>
          ))}
        </Flex>
      ),
    },
    {
      key: "issuerName",
      title: t("dns.certificates.issuer"),
      width: 160,
      render: (_, record) => <Typography.Text ellipsis>{record.issuerName || "—"}</Typography.Text>,
    },
    {
      key: "validity",
      title: t("dns.certificates.validity"),
      width: 180,
      render: (_, record) => {
        const state = validityState(record);
        return (
          <div className="flex flex-col gap-1">
            <div>
              <Tag variant="filled" color={state.color}>
                {state.label}
              </Tag>
            </div>
            <Typography.Text type="secondary">
              {record.validityNotAfter ? t("dns.certificates.expires_at", { date: formatDate(record.validityNotAfter) }) : "—"}
            </Typography.Text>
          </div>
        );
      },
    },
    {
      key: "workflow",
      title: t("dns.certificates.workflow"),
      width: 140,
      render: (_, record) =>
        record.workflowId ? (
          <Button icon={<IconExternalLink size="1em" />} size="small" type="link" onClick={() => navigate(`/workflows/${record.workflowId}`)}>
            {t("dns.certificates.workflow_link")}
          </Button>
        ) : (
          <Typography.Text type="secondary">—</Typography.Text>
        ),
    },
  ];

  const certificatesEmptyContent = loading ? (
    <Skeleton active />
  ) : error ? (
    <Empty
      description={getDnsErrorMessage(error)}
      icon={<IconCertificate size={24} />}
      title={t("common.text.nodata_failed")}
      extra={
        <Button icon={<IconReload size="1em" />} onClick={() => refresh()}>
          {t("common.button.reload")}
        </Button>
      }
    />
  ) : (
    <Empty
      description={t("dns.certificates.empty_description")}
      icon={<IconCertificate size={24} />}
      title={t("dns.certificates.empty_title")}
      extra={
        <Button icon={<IconPlus size="1em" />} type="primary" onClick={() => navigate("/workflows/new")}>
          {t("dns.action.create_workflow")}
        </Button>
      }
    />
  );

  const renderMobileCertificateCard = (record: DnsRelatedCertificate) => {
    const state = validityState(record);
    return (
      <Card key={record.id} className="overflow-hidden" size="small" styles={{ body: { padding: "12px 14px" } }}>
        <Flex align="flex-start" gap={10} justify="space-between">
          <Flex align="flex-start" className="min-w-0" gap={10}>
            <div
              className="flex size-10 shrink-0 items-center justify-center rounded-lg"
              style={{
                backgroundColor: "color-mix(in srgb, var(--color-primary) 12%, transparent)",
                color: themeToken.colorPrimary,
              }}
            >
              <IconCertificate size={20} />
            </div>
            <div className="min-w-0">
              <Typography.Text className="block text-[15px]/5 font-semibold break-all">{record.subjectName || "—"}</Typography.Text>
              {record.subjectAltNames && record.subjectAltNames.length > 0 && (
                <Typography.Text className="mt-0.5 block text-xs/5 wrap-break-word" type="secondary">
                  {record.subjectAltNames.join("; ")}
                </Typography.Text>
              )}
            </div>
          </Flex>
          <Tag className="m-0 shrink-0" color={state.color} variant="filled">
            {state.label}
          </Tag>
        </Flex>

        {record.matchedNames.length > 0 && (
          <Flex wrap gap={6} className="mt-2.5">
            {record.matchedNames.map((name) => (
              <Tag key={name} className="m-0 inline-flex items-center gap-1 rounded-md font-mono" color="processing" variant="filled">
                <IconWorld size={12} />
                {name}
              </Tag>
            ))}
          </Flex>
        )}

        <div
          className="mt-2.5 flex flex-col gap-1.5 border-t pt-2 text-xs"
          style={{ borderColor: themeToken.colorBorderSecondary, color: themeToken.colorTextSecondary }}
        >
          <span className="inline-flex items-start gap-1.5">
            <IconBuildingBank className="mt-0.5 shrink-0" size={13} />
            <span className="min-w-0 wrap-break-word">
              {t("dns.certificates.issuer")}: {record.issuerName || "—"}
            </span>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <IconCalendar className="shrink-0" size={13} />
            {record.validityNotAfter ? t("dns.certificates.expires_at", { date: formatDate(record.validityNotAfter) }) : `${t("dns.certificates.validity")}: —`}
          </span>
        </div>

        {record.workflowId && (
          <Button
            className="mt-1.5 px-0"
            icon={<IconExternalLink size="1em" />}
            size="small"
            type="link"
            onClick={() => navigate(`/workflows/${record.workflowId}`)}
          >
            {t("dns.certificates.workflow_link")}
          </Button>
        )}
      </Card>
    );
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <Typography.Text type="secondary">{t("dns.certificates.description")}</Typography.Text>
        <Flex gap={8} wrap className="shrink-0">
          <Button className="flex-1 sm:flex-none" icon={<IconReload size="1em" />} loading={loading} onClick={() => refresh()}>
            {t("dns.action.refresh")}
          </Button>
          <Button className="flex-1 sm:flex-none" icon={<IconPlus size="1em" />} type="primary" onClick={() => navigate("/workflows/new")}>
            {t("dns.action.create_workflow")}
          </Button>
        </Flex>
      </div>

      {isMobile ? (
        loading && rows.length === 0 ? (
          <Card size="small">
            <Skeleton active paragraph={{ rows: 4 }} />
          </Card>
        ) : rows.length > 0 ? (
          <Spin spinning={loading}>
            <div className="flex flex-col gap-2">{rows.map(renderMobileCertificateCard)}</div>
          </Spin>
        ) : (
          <Card size="small" styles={{ body: { padding: "8px 12px" } }}>
            {certificatesEmptyContent}
          </Card>
        )
      ) : (
        <Table<DnsRelatedCertificate>
          columns={columns}
          dataSource={rows}
          loading={loading}
          locale={{ emptyText: certificatesEmptyContent }}
          pagination={false}
          rowKey={(record) => record.id}
          scroll={{ x: "max(100%, 960px)" }}
          size="middle"
          tableLayout="fixed"
        />
      )}
    </div>
  );
};

export default DnsZoneCertificatesTab;
