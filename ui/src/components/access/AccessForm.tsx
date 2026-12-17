/* eslint-disable react-refresh/only-export-components -- AccessForm exposes its provider-filter hook through Object.assign, a pattern shared with the upstream Certimate UI. */
import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { Form, type FormInstance, Input, Switch } from "antd";
import { createSchemaFieldRule } from "antd-zod";
import { z } from "zod";

import AccessProviderSelect from "@/components/provider/AccessProviderSelect";
import { type AccessModel } from "@/domain/access";
import { isDnsManagedAccessProvider } from "@/domain/dns";
import { ACCESS_PROVIDERS, ACCESS_USAGES } from "@/domain/provider";
import { useAntdForm } from "@/hooks";

import { FormNestedFieldsContextProvider } from "./forms/_context";
import { useProviderFilterByUsage } from "./forms/_hooks";
import AccessConfigFieldsProvider from "./forms/AccessConfigFieldsProvider";

export type AccessFormModes = "create" | "modify";
export type AccessFormUsages = "dns" | "hosting" | "dns-hosting" | "ca" | "notification";

export interface AccessFormProps {
  className?: string;
  style?: React.CSSProperties;
  disabled?: boolean;
  initialValues?: Nullish<MaybeModelRecord<AccessModel>>;
  form: FormInstance;
  mode: AccessFormModes;
  usage?: AccessFormUsages;
  onFormValuesChange?: (changedValues: Nullish<MaybeModelRecord<AccessModel>>, values: Nullish<MaybeModelRecord<AccessModel>>) => void;
}

const AccessForm = ({ className, style, disabled, initialValues, mode, usage, onFormValuesChange, ...props }: AccessFormProps) => {
  const { t } = useTranslation();

  const providerFilter = useProviderFilterByUsage(usage);

  const formSchema = z.object({
    name: z.string().nonempty().max(64),
    provider: z.enum(ACCESS_PROVIDERS),
    config: z.any(),
    reserve: z.string().nullish(),
    manageDns: z.boolean().optional(),
  });
  const formRule = createSchemaFieldRule(formSchema);
  const mergedInitialValues = useMemo(() => {
    const base = { ...(initialValues as Record<string, unknown> | undefined) };
    if (mode === "create" && (usage === "dns" || usage === "dns-hosting") && base.manageDns === undefined) {
      base.manageDns = true;
    }
    return base;
  }, [initialValues, mode, usage]);
  const { form: formInst, formProps } = useAntdForm<z.infer<typeof formSchema>>({
    form: props.form,
    name: "accessForm",
    initialValues: mergedInitialValues as z.infer<typeof formSchema>,
  });

  const fieldProvider = Form.useWatch("provider", { form: formInst, preserve: true });
  const canManageDns = mode === "create" && (usage === "dns" || usage === "dns-hosting" || usage == null) && isDnsManagedAccessProvider(fieldProvider);

  const renderNestedFieldProviderComponent = AccessConfigFieldsProvider.useComponent(fieldProvider, {
    initProps: (provider) => {
      let props: object = { disabled: disabled };

      switch (provider) {
        case ACCESS_PROVIDERS.WEBHOOK:
          {
            props = {
              ...props,
              usage: usage === "notification" ? "notification" : usage === "hosting" || usage === "dns-hosting" ? "deployment" : "none",
            };
          }
          break;
      }

      return props;
    },
    deps: [disabled, usage],
  });

  return (
    <Form
      className={className}
      style={style}
      {...formProps}
      clearOnDestroy={true}
      disabled={disabled}
      form={formInst}
      layout="vertical"
      preserve={false}
      scrollToFirstError
      onValuesChange={onFormValuesChange}
    >
      <Form.Item name="name" label={t("access.form.name.label")} rules={[formRule]}>
        <Input placeholder={t("access.form.name.placeholder")} />
      </Form.Item>

      <Form.Item
        name="provider"
        label={t("access.form.provider.label")}
        extra={usage === "dns-hosting" ? <span dangerouslySetInnerHTML={{ __html: t("access.form.provider.help") }}></span> : null}
        rules={[formRule]}
      >
        <AccessProviderSelect
          disabled={mode !== "create"}
          placeholder={t("access.form.provider.placeholder")}
          showOptionTags={
            usage == null || (usage === "dns-hosting" ? { ["builtin"]: true, [ACCESS_USAGES.DNS]: true, [ACCESS_USAGES.HOSTING]: true } : { ["builtin"]: true })
          }
          showSearch={!disabled}
          onFilter={providerFilter}
        />
      </Form.Item>

      <FormNestedFieldsContextProvider value={{ parentNamePath: "config" }}>
        {renderNestedFieldProviderComponent && <>{renderNestedFieldProviderComponent}</>}
      </FormNestedFieldsContextProvider>

      {canManageDns && (
        <Form.Item extra={t("access.form.dns_management.help")} label={t("access.form.dns_management.label")} name="manageDns" valuePropName="checked">
          <Switch />
        </Form.Item>
      )}
    </Form>
  );
};

const _default = Object.assign(AccessForm, {
  useProviderFilterByUsage,
});

export default _default;
