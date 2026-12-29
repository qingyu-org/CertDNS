import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconBell, IconPlayerPlay } from "@tabler/icons-react";
import { Alert, App, Button, Divider, Flex, Form, Modal, Select, Skeleton, Switch, Typography } from "antd";

import { getNotificationAccounts, getSettings, runMaintenance, updateSettings } from "@/api/dns";
import { type DnsMaintenanceResult, type DnsNotificationAccount, type DnsSettings } from "@/domain/dns";
import { unwrapErrMsg } from "@/utils/error";

export interface DnsSettingsModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSaved?: (settings: DnsSettings) => void;
  onMaintenanceFinished?: () => void;
}

interface SettingsFormValues {
  reminderEnabled: boolean;
  thresholdDays: string[];
  notificationAccessIds: string[];
}

const DEFAULT_THRESHOLDS = [30, 14, 7, 3, 1, 0];

const DnsSettingsModal = ({ open, onOpenChange, onSaved, onMaintenanceFinished }: DnsSettingsModalProps) => {
  const { t } = useTranslation();
  const { message, modal, notification } = App.useApp();
  const [formInst] = Form.useForm<SettingsFormValues>();

  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [settings, setSettings] = useState<DnsSettings | null>(null);
  const [saving, setSaving] = useState(false);
  const [accounts, setAccounts] = useState<DnsNotificationAccount[]>([]);
  const [running, setRunning] = useState(false);
  const [maintenanceResult, setMaintenanceResult] = useState<DnsMaintenanceResult | null>(null);
  const [maintenanceError, setMaintenanceError] = useState("");

  const loadData = async () => {
    setLoading(true);
    setLoadError("");
    setSettings(null);
    try {
      const [loadedSettings, notifAccounts] = await Promise.all([getSettings(), getNotificationAccounts()]);
      setAccounts(notifAccounts);
      setSettings(loadedSettings);
    } catch (err) {
      setLoadError(unwrapErrMsg(err));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!open) return;
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setMaintenanceResult(null);
    setMaintenanceError("");
    loadData();
  }, [open]);

  const handleSave = async () => {
    let values: SettingsFormValues;
    try {
      values = await formInst.validateFields();
    } catch {
      return;
    }
    const thresholds: number[] = [];
    for (const raw of values.thresholdDays ?? []) {
      const trimmed = String(raw).trim();
      if (!/^\d+$/.test(trimmed)) {
        formInst.setFields([{ name: "thresholdDays", errors: [t("dns.settings.thresholds_invalid")] }]);
        return;
      }
      const num = Number(trimmed);
      if (!Number.isInteger(num) || num < 0 || num > 365) {
        formInst.setFields([{ name: "thresholdDays", errors: [t("dns.settings.thresholds_invalid")] }]);
        return;
      }
      if (!thresholds.includes(num)) thresholds.push(num);
    }
    if (thresholds.length === 0) {
      formInst.setFields([{ name: "thresholdDays", errors: [t("dns.settings.thresholds_invalid")] }]);
      return;
    }
    setSaving(true);
    try {
      const saved = await updateSettings({
        reminderEnabled: values.reminderEnabled,
        thresholdDays: thresholds,
        notificationAccessIds: values.notificationAccessIds ?? [],
      });
      message.success(t("dns.settings.saved"));
      onSaved?.(saved);
      onOpenChange(false);
    } catch (err) {
      notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
    } finally {
      setSaving(false);
    }
  };

  const handleRunMaintenance = () => {
    modal.confirm({
      title: t("dns.settings.maintenance_title"),
      content: t("dns.settings.maintenance_help"),
      okText: t("dns.settings.maintenance_run"),
      onOk: async () => {
        setRunning(true);
        setMaintenanceError("");
        setMaintenanceResult(null);
        try {
          const res = await runMaintenance();
          setMaintenanceResult(res);
          onMaintenanceFinished?.();
        } catch (err) {
          setMaintenanceError(unwrapErrMsg(err));
          notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
        } finally {
          setRunning(false);
        }
      },
    });
  };

  return (
    <Modal
      destroyOnHidden
      footer={
        <Flex gap="small" justify="end" wrap>
          <Button disabled={saving} onClick={() => onOpenChange(false)}>
            {t("common.button.cancel")}
          </Button>
          <Button disabled={loading || !!loadError} loading={saving} type="primary" onClick={handleSave}>
            {t("dns.settings.save")}
          </Button>
        </Flex>
      }
      mask={{ closable: !saving }}
      open={open}
      title={
        <Flex align="center" gap={8}>
          <IconBell size="1.2em" />
          <span>{t("dns.settings.title")}</span>
        </Flex>
      }
      width={600}
      onCancel={() => {
        if (!saving) onOpenChange(false);
      }}
    >
      {loading || (!settings && !loadError) ? (
        <Skeleton active paragraph={{ rows: 5 }} />
      ) : loadError ? (
        <Alert
          showIcon
          description={loadError}
          title={t("common.text.nodata_failed")}
          type="error"
          action={
            <Button size="small" onClick={loadData}>
              {t("common.button.reload")}
            </Button>
          }
        />
      ) : (
        <Form<SettingsFormValues>
          form={formInst}
          initialValues={{
            reminderEnabled: settings?.reminderEnabled ?? true,
            thresholdDays: (settings?.thresholdDays?.length ? settings.thresholdDays : DEFAULT_THRESHOLDS).map((d) => String(d)),
            notificationAccessIds: settings?.notificationAccessIds ?? [],
          }}
          layout="vertical"
          preserve={false}
        >
          <Form.Item extra={t("dns.settings.reminder_enabled_help")} label={t("dns.settings.reminder_enabled")} name="reminderEnabled" valuePropName="checked">
            <Switch />
          </Form.Item>

          <Form.Item
            extra={t("dns.settings.thresholds_help")}
            label={t("dns.settings.thresholds")}
            name="thresholdDays"
            rules={[{ required: true, message: t("dns.settings.thresholds_invalid") }]}
          >
            <Select
              className="w-full"
              mode="tags"
              options={DEFAULT_THRESHOLDS.map((d) => ({ value: String(d), label: String(d) }))}
              placeholder={t("dns.settings.thresholds_placeholder")}
              tokenSeparators={[",", " ", "，"]}
            />
          </Form.Item>

          <Form.Item
            extra={accounts.length === 0 ? t("dns.settings.notification_accounts_empty") : undefined}
            label={t("dns.settings.notification_accounts")}
            name="notificationAccessIds"
          >
            <Select
              allowClear
              className="w-full"
              mode="multiple"
              options={accounts.map((a) => ({ value: a.id, label: `${a.name} · ${a.provider}` }))}
              placeholder={t("dns.settings.notification_accounts_placeholder")}
              showSearch
              optionFilterProp="label"
            />
          </Form.Item>

          <Divider className="my-4" />

          <div className="flex flex-col gap-3">
            <div>
              <Typography.Text strong>{t("dns.settings.maintenance_title")}</Typography.Text>
              <div>
                <Typography.Text type="secondary">{t("dns.settings.maintenance_help")}</Typography.Text>
              </div>
            </div>
            <Flex align="center" gap={8} wrap>
              <Button icon={<IconPlayerPlay size="1em" />} loading={running} onClick={handleRunMaintenance}>
                {t("dns.settings.maintenance_run")}
              </Button>
            </Flex>
            {maintenanceResult && (
              <Alert
                showIcon
                description={t("dns.settings.maintenance_result", {
                  rdapUpdated: maintenanceResult.rdapUpdated,
                  rdapChecked: maintenanceResult.rdapChecked,
                  synced: maintenanceResult.syncZones,
                  syncFailed: maintenanceResult.syncFailed,
                  sent: maintenanceResult.reminders?.sent ?? 0,
                  failed: maintenanceResult.reminders?.failed ?? 0,
                })}
                type="success"
              />
            )}
            {maintenanceError && <Alert showIcon description={maintenanceError} type="error" />}
          </div>
        </Form>
      )}
    </Modal>
  );
};

export default DnsSettingsModal;
