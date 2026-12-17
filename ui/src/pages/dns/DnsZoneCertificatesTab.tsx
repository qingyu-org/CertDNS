import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { IconCertificate, IconExternalLink, IconPlus, IconReload } from "@tabler/icons-react";
import { useRequest } from "ahooks";
import { Button, Flex, Skeleton, Table, type TableProps, Tag, Typography } from "antd";
import dayjs from "dayjs";
import { ClientResponseError } from "pocketbase";

import { getDnsErrorMessage, getZoneCertificates } from "@/api/dns";
import { formatDate } from "@/components/dns/utils";
import Empty from "@/components/Empty";
import { type DnsRelatedCertificate } from "@/domain/dns";

export interface DnsZoneCertificatesTabProps {
  zoneId: string;
}

const DnsZoneCertificatesTab = ({ zoneId }: DnsZoneCertificatesTabProps) => {
  const { t } = useTranslation();
  const navigate = useNavigate();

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
            <Tag key={name} className="m-0 font-mono" color="processing">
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
              <Tag bordered={false} color={state.color}>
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

  return (
    <div className="flex flex-col gap-3">
      <Flex align="center" gap={8} justify="space-between" wrap>
        <Typography.Text type="secondary">{t("dns.certificates.description")}</Typography.Text>
        <Flex gap={8} wrap>
          <Button icon={<IconReload size="1em" />} loading={loading} onClick={() => refresh()}>
            {t("dns.action.refresh")}
          </Button>
          <Button icon={<IconPlus size="1em" />} type="primary" onClick={() => navigate("/workflows/new")}>
            {t("dns.action.create_workflow")}
          </Button>
        </Flex>
      </Flex>

      <Table<DnsRelatedCertificate>
        columns={columns}
        dataSource={rows}
        loading={loading}
        locale={{
          emptyText: loading ? (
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
          ),
        }}
        pagination={false}
        rowKey={(record) => record.id}
        scroll={{ x: "max(100%, 860px)" }}
        size="middle"
      />
    </div>
  );
};

export default DnsZoneCertificatesTab;
