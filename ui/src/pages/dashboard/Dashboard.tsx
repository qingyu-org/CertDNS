import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import {
  IconActivity,
  IconAlertHexagon,
  IconBox,
  IconCertificate,
  IconCirclePlus,
  IconConfetti,
  IconExternalLink,
  IconHexagonLetterX,
  IconHistory,
  IconLock,
  IconPlugConnected,
  IconReload,
  IconRoute,
  IconShieldCheckered,
} from "@tabler/icons-react";
import { useRequest } from "ahooks";
import { App, Button, Card, Col, Row, Skeleton, Table, type TableProps, Typography, theme } from "antd";
import dayjs from "dayjs";
import { ClientResponseError } from "pocketbase";

import { get as getStatistics } from "@/api/statistics";
import Empty from "@/components/Empty";
import WorkflowRunDetailDrawer from "@/components/workflow/WorkflowRunDetailDrawer";
import WorkflowStatus from "@/components/workflow/WorkflowStatus";
import { APP_DOWNLOAD_URL } from "@/domain/app";
import { type Statistics } from "@/domain/statistics";
import { type WorkflowRunModel } from "@/domain/workflowRun";
import { useVersionChecker } from "@/hooks";
import { get as getWorkflowRun, list as listWorkflowRuns } from "@/repository/workflowRun";
import { mergeCls } from "@/utils/css";
import { unwrapErrMsg } from "@/utils/error";

const Dashboard = () => {
  const { t } = useTranslation();

  return (
    <div className="px-6 py-4">
      <div className="container">
        <h1>{t("dashboard.page.heading")}</h1>
        <p className="mt-1 text-base text-gray-500 dark:text-gray-400">{t("dashboard.page.subheading")}</p>
      </div>

      <div className="container">
        <div className="mt-6">
          <StatisticCards />
        </div>

        <div className="mt-8">
          <h3 className="mb-3">{t("dashboard.shortcut")}</h3>
          <Shortcuts />
        </div>

        <div className="mt-8">
          <h3 className="mb-3">{t("dashboard.recent_workflow_runs")}</h3>
          <WorkflowRunHistoryTable />
        </div>
      </div>
    </div>
  );
};

const StatisticCard = ({
  className,
  accentColor,
  label,
  loading,
  icon,
  value,
  onClick,
}: {
  className?: string;
  accentColor: string;
  label: React.ReactNode;
  loading?: boolean;
  icon: React.ReactNode;
  value?: string | number | React.ReactNode;
  onClick?: () => void;
}) => {
  const { token: themeToken } = theme.useToken();

  return (
    <Card
      className={mergeCls("size-full overflow-hidden", className)}
      style={{
        background: `linear-gradient(145deg, color-mix(in srgb, ${accentColor} 9%, var(--color-background)) 0%, var(--color-background) 72%)`,
      }}
      styles={{ body: { padding: 0 } }}
      hoverable
      loading={loading}
      onClick={onClick}
    >
      <div className="relative overflow-hidden p-5 max-sm:p-4">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -top-12 -right-10 size-32 rounded-full blur-2xl"
          style={{ backgroundColor: `color-mix(in srgb, ${accentColor} 14%, transparent)` }}
        />
        <div className="relative flex items-center justify-between gap-3 max-sm:gap-2">
          <div className="min-w-0">
            <div className="truncate text-sm font-medium max-sm:text-xs" style={{ color: themeToken.colorTextSecondary }}>
              {label}
            </div>
            <div
              className="mt-2 truncate text-3xl font-semibold tracking-tight tabular-nums max-sm:mt-1 max-sm:text-2xl"
              style={{ color: themeToken.colorText }}
            >
              {value}
            </div>
          </div>
          <div
            className="flex size-11 shrink-0 items-center justify-center rounded-2xl border shadow-sm max-sm:size-9"
            style={{
              backgroundColor: `color-mix(in srgb, ${accentColor} 11%, var(--color-background))`,
              borderColor: `color-mix(in srgb, ${accentColor} 22%, transparent)`,
              color: accentColor,
            }}
          >
            {icon}
          </div>
        </div>
      </div>
    </Card>
  );
};

const StatisticCards = ({ className, style }: { className?: string; style?: React.CSSProperties }) => {
  const navigate = useNavigate();

  const { t } = useTranslation();

  const { notification } = App.useApp();

  const cardGridSpans = {
    xs: { flex: "50%" },
    md: { flex: "50%" },
    lg: { flex: "33.3333%" },
    xl: { flex: "33.3333%" },
    xxl: { flex: "20%" },
  };

  const [statistics, setStatistics] = useState<Statistics>();

  const { loading } = useRequest(
    () => {
      return getStatistics();
    },
    {
      onSuccess: (res) => {
        setStatistics(res.data);
      },
      onError: (err) => {
        if (err instanceof ClientResponseError && err.isAbort) {
          return;
        }

        console.error(err);
        notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });

        throw err;
      },
    }
  );

  return (
    <div className={className} style={style}>
      <Row className="justify-stretch" gutter={[16, 16]}>
        <Col className="overflow-hidden" {...cardGridSpans}>
          <StatisticCard
            accentColor="var(--color-info)"
            icon={<IconShieldCheckered size={24} stroke={1.75} />}
            label={t("dashboard.statistics.all_certificates")}
            loading={loading}
            value={statistics?.certificateTotal ?? "-"}
            onClick={() => navigate("/certificates")}
          />
        </Col>
        <Col className="overflow-hidden" {...cardGridSpans}>
          <StatisticCard
            accentColor="var(--color-warning)"
            icon={<IconAlertHexagon size={24} stroke={1.75} />}
            label={t("dashboard.statistics.expiring_soon_certificates")}
            loading={loading}
            value={statistics?.certificateExpiringSoon ?? "-"}
            onClick={() => navigate("/certificates?state=expiringSoon")}
          />
        </Col>
        <Col className="overflow-hidden" {...cardGridSpans}>
          <StatisticCard
            accentColor="var(--color-error)"
            icon={<IconHexagonLetterX size={24} stroke={1.75} />}
            label={t("dashboard.statistics.expired_certificates")}
            loading={loading}
            value={statistics?.certificateExpired ?? "-"}
            onClick={() => navigate("/certificates?state=expired")}
          />
        </Col>
        <Col className="overflow-hidden" {...cardGridSpans}>
          <StatisticCard
            accentColor="var(--color-info)"
            icon={<IconRoute size={24} stroke={1.75} />}
            label={t("dashboard.statistics.all_workflows")}
            loading={loading}
            value={statistics?.workflowTotal ?? "-"}
            onClick={() => navigate("/workflows")}
          />
        </Col>
        <Col className="overflow-hidden" {...cardGridSpans}>
          <StatisticCard
            accentColor="var(--color-success)"
            icon={<IconActivity size={24} stroke={1.75} />}
            label={t("dashboard.statistics.enabled_workflows")}
            loading={loading}
            value={statistics?.workflowEnabled ?? "-"}
            onClick={() => navigate("/workflows?state=enabled")}
          />
        </Col>
      </Row>
    </div>
  );
};

const Shortcuts = ({ className, style }: { className?: string; style?: React.CSSProperties }) => {
  const navigate = useNavigate();

  const { t } = useTranslation();

  const { hasUpdate } = useVersionChecker();

  return (
    <div className={className} style={style}>
      <div className="flex flex-wrap items-center gap-3">
        <Button
          className="shadow-sm"
          icon={<IconCirclePlus color="var(--color-primary)" size="1.25em" />}
          size="large"
          onClick={() => navigate("/workflows/new")}
        >
          <span className="text-sm">{t("dashboard.shortcut.create_workflow")}</span>
        </Button>
        <Button className="shadow-sm" icon={<IconLock color="var(--color-warning)" size="1.25em" />} size="large" onClick={() => navigate("/settings/account")}>
          <span className="text-sm">{t("dashboard.shortcut.change_account")}</span>
        </Button>
        <Button
          className="shadow-sm"
          icon={<IconPlugConnected color="var(--color-info)" size="1.25em" />}
          size="large"
          onClick={() => navigate("/settings/ssl-provider")}
        >
          <span className="text-sm">{t("dashboard.shortcut.configure_ca")}</span>
        </Button>
        {hasUpdate && (
          <Button
            className="shadow-sm"
            icon={<IconConfetti className="animate-bounce" color="var(--color-error)" size="1.25em" />}
            size="large"
            onClick={() => window.open(APP_DOWNLOAD_URL, "_blank")}
          >
            <span className="text-sm">{t("dashboard.shortcut.upgrade")}</span>
          </Button>
        )}
      </div>
    </div>
  );
};

const WorkflowRunHistoryTable = ({ className, style }: { className?: string; style?: React.CSSProperties }) => {
  const navigate = useNavigate();

  const { t } = useTranslation();

  const { notification } = App.useApp();

  const [tableData, setTableData] = useState<WorkflowRunModel[]>([]);
  const tableColumns: TableProps<WorkflowRunModel>["columns"] = [
    {
      key: "$index",
      align: "center",
      fixed: "left",
      width: 48,
      render: (_, __, index) => index + 1,
    },
    {
      key: "id",
      title: "ID",
      width: 160,
      render: (_, record) => <span className="font-mono">{record.id}</span>,
    },
    {
      key: "workflow",
      title: t("workflow_run.props.workflow"),
      render: (_, record) => {
        const workflow = record.expand?.workflowRef;
        return (
          <div className="max-w-full truncate">
            <Typography.Link
              ellipsis
              onClick={() => {
                if (workflow) {
                  navigate(`/workflows/${workflow.id}`);
                }
              }}
            >
              {workflow?.name ?? <span className="font-mono">{`#${record.workflowRef}`}</span>}
            </Typography.Link>
          </div>
        );
      },
    },
    {
      key: "status",
      title: t("workflow_run.props.status"),
      render: (_, record) => {
        return <WorkflowStatus type="filled" value={record.status} />;
      },
    },
    {
      key: "startedAt",
      title: t("workflow_run.props.started_at"),
      ellipsis: true,
      render: (_, record) => {
        if (record.startedAt) {
          return dayjs(record.startedAt).format("YYYY-MM-DD HH:mm:ss");
        }

        return <></>;
      },
    },
    {
      key: "endedAt",
      title: t("workflow_run.props.ended_at"),
      ellipsis: true,
      render: (_, record) => {
        if (record.endedAt) {
          return dayjs(record.endedAt).format("YYYY-MM-DD HH:mm:ss");
        }

        return <></>;
      },
    },
    {
      key: "artifacts",
      title: t("workflow_run.props.artifacts"),
      width: 160,
      render: (_, record) => {
        if (record.outputs && record.outputs.length > 0) {
          const keys = new Set<string>();
          const icons: React.ReactNode[] = [];

          for (const output of record.outputs) {
            if (output.type === "ref" && output.value?.split("#")?.at(0) === "certificate") {
              const KEY = "certificate";
              if (keys.has(KEY)) continue;

              keys.add(KEY);
              icons.push(<IconCertificate key={KEY} size="1.25em" />);
            } else {
              const KEY = "other";
              if (keys.has(KEY)) continue;

              keys.add(KEY);
              icons.push(<IconBox key={KEY} size="1.25em" />);
            }
          }

          return <div className="flex items-center gap-2">{icons}</div>;
        }

        return <></>;
      },
    },
  ];

  const {
    loading,
    error: loadError,
    run: refreshData,
  } = useRequest(
    () => {
      return listWorkflowRuns({
        page: 1,
        perPage: 15,
        expand: true,
      });
    },
    {
      onSuccess: (res) => {
        setTableData(res.items);
      },
      onError: (err) => {
        if (err instanceof ClientResponseError && err.isAbort) {
          return;
        }

        console.error(err);
        notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });

        throw err;
      },
    }
  );

  const handleReloadClick = () => {
    if (loading) return;

    refreshData();
  };

  const { drawerProps: detailDrawerProps, ...detailDrawer } = WorkflowRunDetailDrawer.useDrawer();

  const handleRecordDetailClick = (workflowRun: WorkflowRunModel) => {
    const drawer = detailDrawer.open({ data: workflowRun, loading: true });
    getWorkflowRun(workflowRun.id).then((data) => {
      drawer.safeUpdate({ data, loading: false });
    });
  };

  return (
    <div className={className} style={style}>
      <Table<WorkflowRunModel>
        columns={tableColumns}
        dataSource={tableData}
        loading={loading}
        locale={{
          emptyText: loading ? (
            <Skeleton />
          ) : (
            <Empty
              className="py-24"
              title={loadError ? t("common.text.nodata_failed") : t("common.text.nodata")}
              description={loadError ? unwrapErrMsg(loadError) : t("dashboard.recent_workflow_runs.nodata.description")}
              icon={<IconHistory size={24} />}
              extra={
                loadError ? (
                  <Button ghost icon={<IconReload size="1.25em" />} type="primary" onClick={handleReloadClick}>
                    {t("common.button.reload")}
                  </Button>
                ) : (
                  <Button icon={<IconExternalLink size="1.25em" />} type="primary" onClick={() => navigate("/workflows")}>
                    {t("dashboard.recent_workflow_runs.nodata.button")}
                  </Button>
                )
              }
            />
          ),
        }}
        pagination={false}
        rowClassName="cursor-pointer"
        rowKey={(record) => record.id}
        scroll={{ x: "max(100%, 720px)" }}
        onRow={(record) => ({
          onClick: () => {
            handleRecordDetailClick(record);
          },
        })}
      />

      <WorkflowRunDetailDrawer {...detailDrawerProps} />
    </div>
  );
};

export default Dashboard;
