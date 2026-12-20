import { useEffect, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { App, Col, Form, Input, InputNumber, Row, Select, Switch } from "antd";

import { DnsApiError, createRecord, updateRecord } from "@/api/dns";
import LineSelect from "@/components/dns/LineSelect";
import { resolveLineName } from "@/components/dns/utils";
import ModalForm from "@/components/ModalForm";
import { type DnsLine, type DnsProviderCapabilities, type DnsRecord, type DnsRecordInput, type DnsZone } from "@/domain/dns";
import { unwrapErrMsg } from "@/utils/error";

export interface RecordFormModalProps {
  open: boolean;
  zone: DnsZone;
  capabilities: DnsProviderCapabilities;
  lines: DnsLine[];
  linesLoading?: boolean;
  record?: DnsRecord | null;
  onOpenChange: (open: boolean) => void;
  onSubmitted: () => void;
}

interface RecordFormValues {
  type: string;
  name: string;
  value: string;
  lineId?: string;
  ttl: number;
  priority?: number;
  weight?: number;
  port?: number;
  proxied?: boolean;
  remark?: string;
}

const RecordFormModal = ({ open, zone, capabilities, lines, linesLoading, record, onOpenChange, onSubmitted }: RecordFormModalProps) => {
  const { t } = useTranslation();
  const { message, notification } = App.useApp();

  const [formInst] = Form.useForm<RecordFormValues>();
  const fieldType = Form.useWatch<string>("type", { form: formInst }) || record?.type || "";
  const isEdit = !!record;
  const isTxtLike = fieldType === "TXT" || fieldType === "CAA" || fieldType === "SRV";
  const lineOptions = useMemo(() => {
    if (!record?.lineId || lines.some((line) => line.id === record.lineId)) return lines;
    return [...lines, { id: record.lineId, name: resolveLineName(record.lineId, record.lineName, lines) }];
  }, [lines, record]);
  const showLine = capabilities.supportsLine && (lineOptions.length > 0 || !!linesLoading);
  const showPriority = capabilities.priorityTypes?.includes(fieldType);
  const showWeight = fieldType === "SRV";
  const showPort = fieldType === "SRV" && capabilities.supportsPort;
  const showProxied = capabilities.supportsProxied && capabilities.proxyTypes?.includes(fieldType);
  const showRemark = capabilities.supportsRemark;
  const minTtl = capabilities.supportsAutoTtl ? 1 : Math.max(1, capabilities.minTtl || 1);
  const maxTtl = Math.max(minTtl, capabilities.maxTtl || 86400);

  useEffect(() => {
    if (!open) return;
    const writable = capabilities.writableRecordTypes ?? [];
    const initialType = record?.type ?? (writable.includes("A") ? "A" : (writable[0] ?? "A"));
    formInst.resetFields();
    formInst.setFieldsValue({
      type: initialType,
      name: record?.name ?? "@",
      value: record?.value ?? "",
      lineId: record?.lineId || capabilities.defaultLineId || lineOptions[0]?.id || "default",
      ttl: record?.ttl ?? Math.min(Math.max(capabilities.defaultTtl || 600, minTtl), maxTtl),
      priority: record?.priority ?? (initialType === "MX" ? 10 : initialType === "SRV" ? 0 : undefined),
      weight: record?.weight ?? (initialType === "SRV" ? 0 : undefined),
      port: record?.port ?? undefined,
      proxied: record?.proxied ?? false,
      remark: capabilities.supportsRemark ? (record?.remark ?? "") : undefined,
    });
  }, [open, record, capabilities, lineOptions, minTtl, maxTtl, formInst]);

  const valuePlaceholder = (() => {
    switch (fieldType) {
      case "A":
        return t("dns.form.value_placeholder_ipv4");
      case "AAAA":
        return t("dns.form.value_placeholder_ipv6");
      case "TXT":
        return t("dns.form.value_placeholder_txt");
      case "CAA":
        return t("dns.form.value_placeholder_caa");
      case "SRV":
        return t("dns.form.value_placeholder_srv");
      case "CNAME":
      case "NS":
      case "MX":
        return t("dns.form.value_placeholder_host");
      default:
        return t("dns.form.value_placeholder");
    }
  })();

  const handleFinish = async (values: RecordFormValues) => {
    const payload: DnsRecordInput = {
      type: fieldType,
      name: values.name,
      value: values.value,
      ttl: values.ttl,
    };
    if (showLine && values.lineId) {
      payload.lineId = values.lineId;
    }
    if (showPriority && values.priority !== undefined && values.priority !== null) {
      payload.priority = values.priority;
    }
    if (showWeight && values.weight !== undefined && values.weight !== null) {
      payload.weight = values.weight;
    }
    if (showPort && values.port !== undefined && values.port !== null) {
      payload.port = values.port;
    }
    if (showProxied) {
      payload.proxied = !!values.proxied;
    }
    if (showRemark) {
      payload.remark = values.remark ?? "";
    }

    try {
      let syncWarning: DnsRecord["syncWarning"] = null;
      if (isEdit && record) {
        const updated = await updateRecord(zone.id, record.id, {
          expectedFingerprint: record.fingerprint,
          expectedVersion: record.version,
          input: payload,
        });
        syncWarning = updated.syncWarning;
      } else {
        const created = await createRecord(zone.id, payload);
        syncWarning = created.syncWarning;
      }
      if (syncWarning) {
        message.warning(t("dns.records.sync_pending", { message: syncWarning.message }));
      } else {
        message.success(t("dns.form.submitted"));
      }
      onSubmitted();
    } catch (err) {
      if (err instanceof DnsApiError && Object.keys(err.fields).length > 0) {
        formInst.setFields(
          Object.entries(err.fields).map(([name, message]) => ({
            name: name as keyof RecordFormValues,
            errors: [message],
          }))
        );
      } else if (err instanceof DnsApiError && err.key === "DNS_RECORD_CONFLICT") {
        message.warning(t("dns.records.conflict"));
        onSubmitted();
        onOpenChange(false);
      } else {
        notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
      }
      throw err;
    }
  };

  const typeOptions = (isEdit && record ? [record.type] : (capabilities.writableRecordTypes ?? [])).map((v) => ({
    value: v,
    label: v,
  }));

  return (
    <ModalForm<RecordFormValues>
      form={formInst}
      modalProps={{ destroyOnHidden: true, mask: { closable: false } }}
      okText={t("dns.form.submit")}
      open={open}
      title={isEdit ? t("dns.form.edit_title") : t("dns.form.create_title")}
      width={640}
      onFinish={handleFinish}
      onOpenChange={(next) => {
        if (!next) {
          formInst.resetFields();
        }
        onOpenChange(next);
      }}
    >
      <Row gutter={[16, 0]}>
        <Col span={8} xs={24} sm={8}>
          <Form.Item
            label={t("dns.form.type")}
            name="type"
            rules={[{ required: true, message: t("dns.form.type_required") }]}
            extra={isEdit ? t("dns.form.type_locked") : undefined}
          >
            <Select disabled={isEdit} options={typeOptions} />
          </Form.Item>
        </Col>
        <Col span={16} xs={24} sm={16}>
          <Form.Item
            label={t("dns.form.name")}
            name="name"
            rules={[{ required: true, whitespace: true, message: t("dns.form.name_required") }]}
            extra={t("dns.form.name_help")}
          >
            <Input allowClear placeholder={t("dns.form.name_placeholder")} />
          </Form.Item>
        </Col>
      </Row>

      {showLine && (
        <Form.Item label={t("dns.form.line")} name="lineId">
          <LineSelect lines={lineOptions} loading={linesLoading} />
        </Form.Item>
      )}

      <Form.Item label={t("dns.form.value")} name="value" rules={[{ required: true, message: t("dns.form.value_required") }]}>
        {isTxtLike ? (
          <Input.TextArea autoSize={{ minRows: 2, maxRows: 6 }} placeholder={valuePlaceholder} />
        ) : (
          <Input allowClear placeholder={valuePlaceholder} />
        )}
      </Form.Item>

      <Row gutter={[16, 0]}>
        {showPriority && (
          <Col span={8} xs={24} sm={8}>
            <Form.Item label={t("dns.form.priority")} name="priority" rules={[{ required: true, message: t("dns.form.srv_fields_required") }]}>
              <InputNumber className="w-full" max={65535} min={0} precision={0} placeholder="0-65535" />
            </Form.Item>
          </Col>
        )}
        {showWeight && (
          <Col span={8} xs={24} sm={8}>
            <Form.Item label={t("dns.form.weight")} name="weight" rules={[{ required: true, message: t("dns.form.srv_fields_required") }]}>
              <InputNumber className="w-full" max={65535} min={0} precision={0} placeholder="0-65535" />
            </Form.Item>
          </Col>
        )}
        {showPort && (
          <Col span={8} xs={24} sm={8}>
            <Form.Item label={t("dns.form.port")} name="port" rules={[{ required: true, message: t("dns.form.srv_fields_required") }]}>
              <InputNumber className="w-full" max={65535} min={1} precision={0} placeholder="1-65535" />
            </Form.Item>
          </Col>
        )}
        <Col span={showPriority || showWeight || showPort ? 12 : 24} xs={24} sm={showPriority || showWeight || showPort ? 12 : 24}>
          <Form.Item
            label={t("dns.form.ttl")}
            name="ttl"
            rules={[
              { required: true, message: t("dns.form.ttl_help", { min: minTtl, max: maxTtl }) },
              {
                validator: async (_, value) => {
                  if (value === undefined || value === null || value === "") return;
                  const num = Number(value);
                  if (!Number.isInteger(num) || num < minTtl || num > maxTtl) {
                    throw new Error(t("dns.form.ttl_help", { min: minTtl, max: maxTtl }));
                  }
                },
              },
            ]}
            extra={
              capabilities.supportsAutoTtl ? t("dns.form.ttl_help_auto", { min: minTtl, max: maxTtl }) : t("dns.form.ttl_help", { min: minTtl, max: maxTtl })
            }
          >
            <InputNumber className="w-full" max={maxTtl} min={minTtl} precision={0} />
          </Form.Item>
        </Col>
      </Row>

      {showProxied && (
        <Form.Item extra={t("dns.form.proxied_help")} label={t("dns.form.proxied")} name="proxied" valuePropName="checked">
          <Switch />
        </Form.Item>
      )}

      {showRemark && (
        <Form.Item label={t("dns.form.remark")} name="remark">
          <Input allowClear maxLength={255} placeholder={t("dns.form.remark_placeholder")} showCount />
        </Form.Item>
      )}
    </ModalForm>
  );
};

export default RecordFormModal;
