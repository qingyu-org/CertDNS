import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconDeviceFloppy, IconEdit, IconRefresh, IconX } from "@tabler/icons-react";
import { Alert, App, Button, Card, Col, DatePicker, Descriptions, Flex, Form, Input, InputNumber, Row, Skeleton, Switch, Tag, Typography } from "antd";
import dayjs, { type Dayjs } from "dayjs";

import { refreshZoneRDAP, updateZone } from "@/api/dns";
import { daysRemainingText, dnsErrorMessage, expiryStateLabelKey, formatDateTime } from "@/components/dns/utils";
import ZoneExpiryTag from "@/components/dns/ZoneExpiryTag";
import Tips from "@/components/Tips";
import { DNS_REGISTRATION_SOURCE_LABEL_KEYS, type DnsZone } from "@/domain/dns";
import { useIsMobile } from "@/hooks";
import { unwrapErrMsg } from "@/utils/error";

export interface DnsZoneInfoTabProps {
  zone: DnsZone;
  onUpdated: (zone: DnsZone) => void;
}

interface SettingsFormValues {
  reminderEnabled: boolean;
  reminderDays: number;
  remark: string;
}

interface RegistrationFormValues {
  registeredAt: Dayjs | null;
  expiresAt: Dayjs | null;
}

const settingsValuesEqual = (a: SettingsFormValues, b: SettingsFormValues): boolean =>
  a.reminderEnabled === b.reminderEnabled && (a.reminderDays ?? 0) === (b.reminderDays ?? 0) && (a.remark ?? "") === (b.remark ?? "");

const DnsZoneInfoTab = ({ zone, onUpdated }: DnsZoneInfoTabProps) => {
  const { t } = useTranslation();
  const { message, modal, notification } = App.useApp();
  const isMobile = useIsMobile();

  const [settingsForm] = Form.useForm<SettingsFormValues>();
  const [registrationForm] = Form.useForm<RegistrationFormValues>();
  const [savingSettings, setSavingSettings] = useState(false);
  const [savingRegistration, setSavingRegistration] = useState(false);
  const [refreshingRDAP, setRefreshingRDAP] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [editingRegistration, setEditingRegistration] = useState(false);

  const locked = zone.registration?.locked ?? false;
  const manualMode = zone.registration?.source === "manual";
  const parentSource = zone.registration?.source === "rdap-parent" || zone.registration?.source === "whois-parent";
  const denicDomain = zone.name.toLowerCase().endsWith(".de");

  const registrationFormValues = (): RegistrationFormValues => {
    const registered = zone.registration?.registeredAt ? dayjs(zone.registration.registeredAt) : null;
    const expires = zone.registration?.expiresAt ? dayjs(zone.registration.expiresAt) : null;
    return {
      registeredAt: registered?.isValid() ? registered : null,
      expiresAt: expires?.isValid() ? expires : null,
    };
  };

  const settingsDirtyRef = useRef(false);
  const zoneIdRef = useRef(zone.id);

  const syncSettingsForm = () => {
    settingsForm.setFieldsValue({
      reminderEnabled: zone.reminderEnabled,
      reminderDays: zone.reminderDays ?? 0,
      remark: zone.remark ?? "",
    });
    settingsDirtyRef.current = false;
  };

  useEffect(() => {
    const zoneChanged = zoneIdRef.current !== zone.id;
    zoneIdRef.current = zone.id;
    // Keep unsaved reminder/remark edits when the same zone is updated from
    // another action, such as saving manual registration dates.
    if (zoneChanged || !settingsDirtyRef.current) {
      syncSettingsForm();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [zone.id, zone.version, zone.updatedAt]);

  const handleSaveSettings = async () => {
    let values: SettingsFormValues;
    try {
      values = await settingsForm.validateFields();
    } catch {
      return;
    }
    setSavingSettings(true);
    try {
      const updated = await updateZone(zone.id, {
        expectedVersion: zone.version,
        reminderEnabled: values.reminderEnabled,
        reminderDays: values.reminderDays ?? 0,
        remark: values.remark ?? "",
      });
      message.success(t("dns.info.registration.saved"));
      // Keep edits made while the request was in flight instead of letting
      // the zone update effect overwrite them with the saved values.
      settingsDirtyRef.current = !settingsValuesEqual(settingsForm.getFieldsValue(), values);
      onUpdated(updated);
    } catch (err) {
      notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
    } finally {
      setSavingSettings(false);
    }
  };

  const startEditingRegistration = () => {
    setEditingRegistration(true);
  };

  const cancelEditingRegistration = () => {
    setEditingRegistration(false);
  };

  const handleSaveRegistration = async () => {
    let values: RegistrationFormValues;
    try {
      values = await registrationForm.validateFields();
    } catch {
      return;
    }
    setSavingRegistration(true);
    try {
      const payload: Parameters<typeof updateZone>[1] = {
        expectedVersion: zone.version,
        registration: {
          locked: false,
          registeredAt: values.registeredAt ? values.registeredAt.toISOString() : "",
          expiresAt: values.expiresAt ? values.expiresAt.toISOString() : "",
        },
      };
      const updated = await updateZone(zone.id, payload);
      message.success(t("dns.info.registration.saved"));
      setEditingRegistration(false);
      onUpdated(updated);
    } catch (err) {
      notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
    } finally {
      setSavingRegistration(false);
    }
  };

  const handleRefreshRDAP = async () => {
    setRefreshingRDAP(true);
    try {
      const updated = await refreshZoneRDAP(zone.id);
      message.success(t("dns.info.registration.rdap_succeeded"));
      setEditingRegistration(false);
      onUpdated(updated);
    } catch (err) {
      notification.error({ title: t("common.text.request_error"), description: dnsErrorMessage(err, t) });
    } finally {
      setRefreshingRDAP(false);
    }
  };

  const handleRestoreAuto = () => {
    modal.confirm({
      title: t("dns.info.registration.restore_auto_confirm_title"),
      content: t("dns.info.registration.restore_auto_confirm_content"),
      okText: t("common.button.confirm"),
      onOk: async () => {
        await handleRefreshRDAP();
      },
    });
  };

  const handleUnlock = async () => {
    setUnlocking(true);
    try {
      const updated = await updateZone(zone.id, {
        expectedVersion: zone.version,
        registration: { locked: false },
      });
      message.success(t("dns.info.registration.saved"));
      onUpdated(updated);
    } catch (err) {
      notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
    } finally {
      setUnlocking(false);
    }
  };

  const sourceKey = DNS_REGISTRATION_SOURCE_LABEL_KEYS[zone.registration?.source ?? "unknown"];
  const sourceLabel = sourceKey ? t(sourceKey) : zone.registration?.source || "—";

  return (
    <Row gutter={[16, 16]}>
      <Col xs={24} xl={13}>
        <Card className="h-full" size="small" title={t("dns.info.base")}>
          {zone.accessDeleted && <Alert className="mb-3" showIcon title={t("dns.info.access_deleted")} type="warning" />}
          <Descriptions bordered column={1} layout={isMobile ? "vertical" : "horizontal"} size="small">
            <Descriptions.Item label={t("dns.info.domain")}>
              <Typography.Text className="font-mono font-medium">{zone.name}</Typography.Text>
            </Descriptions.Item>
            <Descriptions.Item label={t("dns.info.provider")}>{zone.providerName || zone.providerKey}</Descriptions.Item>
            <Descriptions.Item label={t("dns.info.access")}>
              {zone.accessName || "—"}
              {zone.accessProvider ? ` · ${zone.accessProvider}` : ""}
            </Descriptions.Item>
            <Descriptions.Item label={t("dns.info.external_id")}>
              <Typography.Text className="font-mono">{zone.externalId}</Typography.Text>
            </Descriptions.Item>
            <Descriptions.Item label={t("dns.info.state")}>
              <Tag variant="filled" color={zone.state === "sync_error" ? "error" : "success"}>
                {zone.state === "sync_error" ? t("dns.status.sync_error") : t("dns.status.active")}
              </Tag>
              {zone.state === "sync_error" && zone.lastErrorKey && (
                <Typography.Text className="ml-1" type="danger">
                  {zone.lastErrorKey}
                </Typography.Text>
              )}
            </Descriptions.Item>
            <Descriptions.Item label={t("dns.info.nameservers")}>
              {zone.nameservers && zone.nameservers.length > 0 ? (
                <Flex gap={4} wrap>
                  {zone.nameservers.map((ns) => (
                    <Tag key={ns} className="font-mono" color="default" variant="filled">
                      {ns}
                    </Tag>
                  ))}
                </Flex>
              ) : (
                "—"
              )}
            </Descriptions.Item>
            <Descriptions.Item label={t("dns.info.remote_created_at")}>{formatDateTime(zone.remoteCreatedAt)}</Descriptions.Item>
            <Descriptions.Item label={t("dns.info.managed_at")}>{formatDateTime(zone.managedAt)}</Descriptions.Item>
            <Descriptions.Item label={t("dns.info.last_sync")}>{formatDateTime(zone.lastSyncAt)}</Descriptions.Item>
            <Descriptions.Item label={t("dns.info.snapshot_version")}>{t("dns.sync.snapshot_version", { version: zone.snapshotVersion })}</Descriptions.Item>
          </Descriptions>

          <div className="mt-4">
            <Typography.Title level={5}>{t("dns.info.reminder")}</Typography.Title>
            <Form<SettingsFormValues>
              colon={false}
              form={settingsForm}
              layout="vertical"
              onValuesChange={() => (settingsDirtyRef.current = true)}
              preserve={false}
            >
              <Row gutter={[16, 0]}>
                <Col xs={24} sm={8}>
                  <Form.Item label={t("dns.info.reminder_enabled")} name="reminderEnabled" valuePropName="checked">
                    <Switch />
                  </Form.Item>
                </Col>
                <Col xs={24} sm={16}>
                  <Form.Item
                    extra={t("dns.info.reminder_days_help")}
                    label={t("dns.info.reminder_days")}
                    name="reminderDays"
                    rules={[{ required: true, message: t("dns.settings.thresholds_invalid") }]}
                  >
                    <InputNumber className="w-full" max={3650} min={0} precision={0} />
                  </Form.Item>
                </Col>
              </Row>
              <Form.Item label={t("dns.info.remark")} name="remark">
                <Input.TextArea autoSize={{ minRows: 2, maxRows: 4 }} maxLength={255} placeholder={t("dns.info.remark_placeholder")} showCount />
              </Form.Item>
              <Button icon={<IconDeviceFloppy size="1em" />} loading={savingSettings} type="primary" onClick={handleSaveSettings}>
                {t("dns.info.registration.save_settings")}
              </Button>
            </Form>
          </div>
        </Card>
      </Col>

      <Col xs={24} xl={11}>
        <Card className="h-full" size="small" title={t("dns.info.registration_title")}>
          <Flex align="center" gap={10} justify="space-between" wrap className="mb-3">
            <ZoneExpiryTag detailed zone={zone} />
            <Typography.Text type="secondary">
              {t("dns.info.registration.expiry_extra", {
                state: t(expiryStateLabelKey(zone.expiryState)),
                days: daysRemainingText(t, zone.registration ?? { source: "unknown", locked: false }, zone.expiryState),
              })}
            </Typography.Text>
          </Flex>

          <Descriptions column={1} size="small">
            <Descriptions.Item label={t("dns.info.registration.source_label")}>
              <Tag
                variant="filled"
                color={
                  manualMode
                    ? "warning"
                    : zone.registration?.source === "rdap" || zone.registration?.source === "rdap-parent"
                      ? "processing"
                      : zone.registration?.source === "whois" || zone.registration?.source === "whois-parent"
                        ? "cyan"
                        : "default"
                }
              >
                {sourceLabel}
              </Tag>
            </Descriptions.Item>
            <Descriptions.Item label={t("dns.info.registration.checked_at")}>{formatDateTime(zone.registration?.checkedAt)}</Descriptions.Item>
          </Descriptions>

          {locked && (
            <Alert
              action={
                <Button loading={unlocking} onClick={handleUnlock} size="small">
                  {t("dns.info.registration.unlock")}
                </Button>
              }
              className="my-3"
              description={t("dns.info.registration.locked_help")}
              showIcon
              title={t("dns.info.registration.locked")}
              type="warning"
            />
          )}
          {parentSource && <Tips className="mt-3" message={t("dns.info.registration.parent_help")} />}
          {denicDomain && <Tips className="mt-3" message={t("dns.info.registration.denic_help")} />}

          {editingRegistration ? (
            <Form<RegistrationFormValues> className="mt-3" form={registrationForm} initialValues={registrationFormValues()} layout="vertical" preserve={false}>
              <Row gutter={[16, 0]}>
                <Col xs={24} sm={12}>
                  <Form.Item label={t("dns.info.registration.registered_at")} name="registeredAt">
                    <DatePicker allowClear className="w-full" format="YYYY-MM-DD HH:mm" showTime={{ format: "HH:mm" }} />
                  </Form.Item>
                </Col>
                <Col xs={24} sm={12}>
                  <Form.Item label={t("dns.info.registration.expires_at")} name="expiresAt">
                    <DatePicker allowClear className="w-full" format="YYYY-MM-DD HH:mm" showTime={{ format: "HH:mm" }} />
                  </Form.Item>
                </Col>
              </Row>
              <Tips className="mb-3" message={t("dns.info.registration.editing_help")} />
              <Flex gap={8} wrap>
                <Button icon={<IconDeviceFloppy size="1em" />} loading={savingRegistration} type="primary" onClick={handleSaveRegistration}>
                  {t("dns.info.registration.save_registration")}
                </Button>
                <Button disabled={savingRegistration} icon={<IconX size="1em" />} onClick={cancelEditingRegistration}>
                  {t("common.button.cancel")}
                </Button>
              </Flex>
            </Form>
          ) : (
            <>
              <Descriptions bordered className="mt-1" column={1} size="small">
                <Descriptions.Item label={t("dns.info.registration.registered_at")}>{formatDateTime(zone.registration?.registeredAt)}</Descriptions.Item>
                <Descriptions.Item label={t("dns.info.registration.expires_at")}>{formatDateTime(zone.registration?.expiresAt)}</Descriptions.Item>
              </Descriptions>
              <Flex className="mt-3" gap={8} wrap>
                <Button disabled={locked} icon={<IconEdit size="1em" />} onClick={startEditingRegistration}>
                  {t("dns.info.registration.manual_edit")}
                </Button>
                {manualMode ? (
                  <Button disabled={locked} icon={<IconRefresh size="1em" />} loading={refreshingRDAP} onClick={handleRestoreAuto}>
                    {t("dns.info.registration.restore_auto")}
                  </Button>
                ) : (
                  <Button disabled={locked} icon={<IconRefresh size="1em" />} loading={refreshingRDAP} onClick={handleRefreshRDAP}>
                    {refreshingRDAP ? t("dns.info.registration.refresh_rdap_loading") : t("dns.info.registration.refresh_rdap")}
                  </Button>
                )}
              </Flex>
            </>
          )}
        </Card>
      </Col>
    </Row>
  );
};

export const DnsZoneInfoSkeleton = () => <Skeleton active paragraph={{ rows: 8 }} />;

export default DnsZoneInfoTab;
