import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { IconArrowRight, IconLock, IconMail } from "@tabler/icons-react";
import { App, Button, Card, Divider, Form, Input, Space } from "antd";
import { createSchemaFieldRule } from "antd-zod";
import { z } from "zod";

import AppDocument from "@/components/AppDocument";
import AppLocale from "@/components/AppLocale";
import AppTheme from "@/components/AppTheme";
import AppVersion from "@/components/AppVersion";
import { useAntdForm, useBrowserTheme } from "@/hooks";
import { authWithPassword } from "@/repository/admin";
import { unwrapErrMsg } from "@/utils/error";
import { withBasePath } from "@/utils/url";

const Login = () => {
  const navigate = useNavigate();

  const { t } = useTranslation();

  const { notification } = App.useApp();
  const { theme: browserTheme } = useBrowserTheme();

  const bgStyle = useMemo<React.CSSProperties>(() => {
    let svg = "";
    let mask = "";
    if (browserTheme === "dark") {
      svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" width="32" height="32" fill="none" stroke="rgb(202 78 13 / 0.12)"><path d="M0 .5H31.5V32"/></svg>`;
      mask = "white";
    } else {
      svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" width="32" height="32" fill="none" stroke="rgb(249 115 22 / 0.08)"><path d="M0 .5H31.5V32"/></svg>`;
      mask = "black";
    }

    return {
      backgroundImage: `url('data:image/svg+xml;base64,${btoa(svg)}')`,
      maskImage: `linear-gradient(to bottom right, transparent, ${mask}, transparent)`,
    };
  }, [browserTheme]);

  const formSchema = z.object({
    username: z.email(),
    password: z.string().min(10).max(256),
  });
  const formRule = createSchemaFieldRule(formSchema);
  const {
    form: formInst,
    formPending,
    formProps,
  } = useAntdForm<z.infer<typeof formSchema>>({
    initialValues: {
      username: "",
      password: "",
    },
    onSubmit: async (values) => {
      try {
        await authWithPassword(values.username, values.password);
        await navigate("/");
      } catch (err) {
        notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });

        throw err;
      }
    },
  });

  return (
    <div className="relative flex min-h-screen w-full items-center justify-center overflow-hidden px-4 py-8 max-sm:p-0">
      <div aria-hidden="true" className="pointer-events-none absolute inset-0" style={bgStyle}></div>
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-32 -left-24 size-96 rounded-full bg-orange-500/10 blur-3xl dark:bg-orange-500/[0.07]"
      ></div>
      <div aria-hidden="true" className="pointer-events-none absolute -right-24 -bottom-32 size-96 rounded-full bg-sky-500/6 blur-3xl dark:bg-sky-400/4"></div>

      <Card
        className="relative w-120 max-w-full rounded-2xl shadow-xl max-sm:size-full max-sm:max-h-none max-sm:rounded-none max-sm:shadow-none"
        styles={{ body: { padding: 0 } }}
      >
        <div className="flex min-h-full flex-col px-7 py-9 max-sm:min-h-screen max-sm:justify-center max-sm:px-6">
          <div className="mb-8 flex flex-col items-center text-center">
            <div className="relative mb-4">
              <div aria-hidden="true" className="absolute inset-0 rounded-2xl bg-orange-500/20 blur-xl"></div>
              <img
                alt="CertDNS"
                className="relative size-16 rounded-2xl object-cover shadow-sm ring-1 ring-black/5 dark:ring-white/10"
                src={withBasePath("/logo.svg")}
              />
            </div>
            <h1 className="text-2xl font-semibold tracking-tight">CertDNS</h1>
            <p className="mt-1.5 text-sm text-gray-500 dark:text-gray-400">{t("login.page.subtitle")}</p>
          </div>

          <Form {...formProps} form={formInst} disabled={formPending} layout="vertical" requiredMark={false} validateTrigger="onBlur">
            <Form.Item name="username" label={t("login.form.username.label")} rules={[formRule]}>
              <Input
                autoCapitalize="none"
                autoComplete="username"
                autoFocus
                inputMode="email"
                name="username"
                prefix={<IconMail className="text-gray-400 dark:text-gray-500" size="1.15em" />}
                placeholder={t("login.form.username.placeholder")}
                size="large"
                spellCheck={false}
              />
            </Form.Item>

            <Form.Item name="password" label={t("login.form.password.label")} rules={[formRule]}>
              <Input.Password
                autoComplete="current-password"
                name="password"
                prefix={<IconLock className="text-gray-400 dark:text-gray-500" size="1.15em" />}
                placeholder={t("login.form.password.placeholder")}
                size="large"
              />
            </Form.Item>

            <Form.Item className="mt-7 mb-0">
              <Button
                block
                className="shadow-sm"
                htmlType="submit"
                icon={<IconArrowRight size="1.25em" />}
                iconPlacement="end"
                loading={formPending}
                size="large"
                type="primary"
              >
                {t("login.form.submit.button")}
              </Button>
            </Form.Item>
          </Form>

          <div className="mt-8 border-t border-black/5 pt-6 dark:border-white/10">
            <div className="block max-sm:hidden">
              <div className="flex items-center justify-center">
                <Space align="center" separator={<Divider orientation="vertical" />} size={6}>
                  <AppLocale.LinkButton />
                  <AppTheme.LinkButton />
                  <AppDocument.LinkButton />
                  <AppVersion.LinkButton />
                </Space>
              </div>
            </div>
            <div className="hidden max-sm:block">
              <div className="flex items-center justify-center">
                <Space align="center" separator={<Divider orientation="vertical" />} size={6}>
                  <AppLocale.LinkButton />
                  <AppTheme.LinkButton />
                  <AppDocument.LinkButton />
                </Space>
              </div>
              <div className="mt-6 flex items-center justify-center">
                <Space align="center" separator={<Divider orientation="vertical" />} size={6}>
                  <AppVersion.LinkButton />
                </Space>
              </div>
            </div>
          </div>
        </div>
      </Card>
    </div>
  );
};

export default Login;
