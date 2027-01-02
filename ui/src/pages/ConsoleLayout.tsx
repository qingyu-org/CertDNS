import { Suspense, memo, useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, Outlet, useLocation, useNavigate } from "react-router-dom";
import {
  IconBrandGithub,
  IconCertificate,
  IconChevronDown,
  IconChevronUp,
  IconCodeDots,
  IconFingerprint,
  IconHelpCircle,
  IconHierarchy3,
  IconHome,
  IconLayoutDashboard,
  IconLayoutSidebarLeftCollapse,
  IconLayoutSidebarRightCollapse,
  IconMenu2,
  IconPower,
  IconSettings,
  IconWorld,
} from "@tabler/icons-react";
import { Alert, Button, Drawer, Layout, Menu, type MenuProps, Spin, theme } from "antd";

import AppLocale from "@/components/AppLocale";
import AppTheme from "@/components/AppTheme";
import AppVersion from "@/components/AppVersion";
import { expiryStateDotClass } from "@/components/dns/utils";
import Show from "@/components/Show";
import { APP_DOCUMENT_URL, APP_REPO_URL } from "@/domain/app";
import { accessProvidersMap } from "@/domain/provider";
import { useTriggerElement } from "@/hooks";
import { getAuthStore } from "@/repository/admin";
import { useDnsSidebarStore } from "@/stores/dns";
import { isBrowserHappy } from "@/utils/browser";
import { withBasePath } from "@/utils/url";

const ConsoleLayout = () => {
  const navigate = useNavigate();

  const { t } = useTranslation();

  const { token: themeToken } = theme.useToken();

  const [siderCollapsed, setSiderCollapsed] = useState(false);

  const handleLogoutClick = () => {
    auth.clear();
    navigate("/login");
  };

  const handleDocumentClick = () => {
    window.open(APP_DOCUMENT_URL, "_blank");
  };

  const handleGitHubClick = () => {
    window.open(APP_REPO_URL, "_blank");
  };

  const auth = getAuthStore();
  if (!auth.isValid || !auth.isSuperuser) {
    return <Navigate to="/login" />;
  }

  return (
    <Layout className="h-screen bg-background text-foreground">
      <Show when={!isBrowserHappy()}>
        <Alert banner closable showIcon title={t("common.text.happy_browser")} type="warning" />
      </Show>

      <Layout className="h-screen" hasSider>
        <Layout.Sider
          className="group/sider z-20 h-full border-r bg-background max-md:static max-md:hidden"
          style={{ borderColor: themeToken.colorBorderSecondary }}
          theme="light"
          width={siderCollapsed ? 81 : 256}
        >
          <div className="flex size-full flex-col items-center justify-between overflow-hidden select-none">
            <div className="flex min-h-0 w-full flex-1 flex-col px-2">
              <SiderMenu collapsed={siderCollapsed} />
            </div>
            <div className="w-full shrink-0 px-2 pb-2">
              <Menu
                style={{ background: "transparent", borderInlineEnd: "none" }}
                inlineCollapsed={siderCollapsed}
                items={[
                  {
                    key: "document",
                    icon: (
                      <span className="anticon scale-125" role="img">
                        <IconHelpCircle size="1em" />
                      </span>
                    ),
                    label: t("common.menu.gethelp"),
                    onClick: handleDocumentClick,
                  },
                  {
                    key: "logout",
                    danger: true,
                    icon: (
                      <span className="anticon scale-125" role="img">
                        <IconPower size="1em" />
                      </span>
                    ),
                    label: t("common.menu.logout"),
                    onClick: handleLogoutClick,
                  },
                ]}
                mode="inline"
                selectable={false}
              />
            </div>
          </div>
          <div className="absolute top-1/2 right-0 translate-x-1/2 -translate-y-1/2 opacity-0 transition-opacity group-hover/sider:opacity-100">
            <Button
              className="bg-background shadow-sm"
              icon={
                siderCollapsed ? (
                  <IconLayoutSidebarRightCollapse size="1.5em" stroke="1.25" color="#999" />
                ) : (
                  <IconLayoutSidebarLeftCollapse size="1.5em" stroke="1.25" color="#999" />
                )
              }
              shape="circle"
              type="text"
              onClick={() => setSiderCollapsed(!siderCollapsed)}
            />
          </div>
        </Layout.Sider>

        <Layout className="flex flex-col overflow-hidden">
          <Layout.Header
            className="relative border-b shadow-sm md:hidden"
            style={{
              padding: 0,
              borderBottomColor: themeToken.colorBorderSecondary,
            }}
          >
            <div
              aria-hidden="true"
              className="pointer-events-none absolute inset-0 z-0"
              style={{
                backgroundImage:
                  "linear-gradient(rgba(255, 255, 255, 0.063) 1px, transparent 1px), linear-gradient(90deg, rgba(255, 255, 255, 0.063) 1px, transparent 1px)",
                backgroundSize: "20px 20px",
              }}
            />
            <div className="relative z-10 flex size-full items-center justify-between overflow-hidden px-4">
              <div className="flex min-w-0 items-center gap-2">
                <SiderMenuDrawer trigger={<Button icon={<IconMenu2 size="1.25em" stroke="1.25" />} />} />
                <div className="flex min-w-0 items-center gap-2">
                  <img alt="" className="size-7 shrink-0 rounded-lg object-cover ring-1 ring-black/5 dark:ring-white/10" src={withBasePath("/logo.svg")} />
                  <span className="truncate text-sm font-semibold tracking-tight">CertDNS</span>
                </div>
              </div>
              <div className="flex min-w-0 grow items-center justify-end gap-2 overflow-hidden sm:gap-4">
                <AppTheme.Dropdown>
                  <Button icon={<AppTheme.Icon size="1.25em" stroke="1.25" />} />
                </AppTheme.Dropdown>
                <AppLocale.Dropdown>
                  <Button icon={<AppLocale.Icon size="1.25em" stroke="1.25" />} />
                </AppLocale.Dropdown>
                <AppVersion.Badge>
                  <Button icon={<IconBrandGithub size="1.25em" stroke="1.25" />} onClick={handleGitHubClick} />
                </AppVersion.Badge>
                <Button danger icon={<IconPower size="1.25em" stroke="1.25" />} onClick={handleLogoutClick} />
              </div>
            </div>
          </Layout.Header>

          <Layout.Content className="relative flex-1 overflow-x-hidden overflow-y-auto">
            <Suspense
              fallback={
                <div className="flex min-h-60 w-full items-center justify-center">
                  <Spin size="large" />
                </div>
              }
            >
              <Outlet />
            </Suspense>
          </Layout.Content>
        </Layout>
      </Layout>
    </Layout>
  );
};

interface SiderMenuProps {
  collapsed?: boolean;
  onSelect?: (key: string) => void;
  scrollRef?: React.RefObject<HTMLDivElement>;
}

const SiderMenu = memo(({ collapsed, onSelect, scrollRef }: SiderMenuProps) => {
  const location = useLocation();
  const navigate = useNavigate();

  const { t } = useTranslation();

  const { token: themeToken } = theme.useToken();

  const zones = useDnsSidebarStore((s) => s.zones);
  const sidebarLoaded = useDnsSidebarStore((s) => s.loaded);
  const refreshSidebar = useDnsSidebarStore((s) => s.refresh);

  const MENU_KEY_HOME = "/";
  const MENU_KEY_WORKFLOWS = "/workflows";
  const MENU_KEY_CERTIFICATES = "/certificates";
  const MENU_KEY_DNS_GROUP = "dns-group";
  const MENU_KEY_DNS = "/dns";
  const MENU_KEY_ACCESSES = "/accesses";
  const MENU_KEY_PRESETS = "/presets";
  const MENU_KEY_SETTINGS = "/settings";

  useEffect(() => {
    if (!sidebarLoaded || location.pathname === "/dns" || location.pathname.startsWith("/dns/")) {
      refreshSidebar();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [location.pathname]);

  const MAX_SIDEBAR_ZONES = 5;
  const [showAllZones, setShowAllZones] = useState(false);
  const activeZoneId = location.pathname.startsWith("/dns/") ? location.pathname.slice("/dns/".length) : "";
  const hasMoreZones = zones.length > MAX_SIDEBAR_ZONES;
  const sidebarZones = showAllZones ? zones : zones.slice(0, MAX_SIDEBAR_ZONES);
  if (!showAllZones && activeZoneId && !sidebarZones.some((zone) => zone.id === activeZoneId)) {
    const activeZone = zones.find((zone) => zone.id === activeZoneId);
    if (activeZone) {
      sidebarZones.splice(MAX_SIDEBAR_ZONES - 1, 1, activeZone);
    }
  }

  const dnsChildren: NonNullable<MenuProps["items"]> = [
    {
      key: MENU_KEY_DNS,
      icon: (
        <span className="anticon scale-125" role="img">
          <IconLayoutDashboard size="1em" />
        </span>
      ),
      label: t("dns.menu.overview"),
    },
    ...sidebarZones.map((zone) => {
      const providerIcon = accessProvidersMap.get(zone.accessProvider)?.icon;
      return {
        key: `/dns/${zone.id}`,
        icon: providerIcon ? (
          <span className="anticon" role="img">
            <img alt="" className="size-4 object-contain" src={providerIcon} />
          </span>
        ) : (
          <span className="anticon" role="img">
            <IconWorld size="1em" />
          </span>
        ),
        label: (
          <span className="flex min-w-0 items-center gap-2" title={`${zone.name} · ${zone.providerName || zone.accessProvider}`}>
            <span className="truncate">{zone.name}</span>
            <span className={`inline-block size-1.5 shrink-0 rounded-full ${expiryStateDotClass(zone.expiryState)}`} />
          </span>
        ),
      };
    }),
    ...(hasMoreZones
      ? [
          {
            key: "dns-more",
            icon: (
              <span className="anticon" role="img">
                {showAllZones ? <IconChevronUp size="1em" /> : <IconChevronDown size="1em" />}
              </span>
            ),
            label: (
              <span className="text-xs" style={{ color: themeToken.colorTextTertiary }}>
                {showAllZones ? t("dns.menu.collapse") : t("dns.menu.more_count", { count: zones.length - MAX_SIDEBAR_ZONES })}
              </span>
            ),
          },
        ]
      : []),
  ];

  const menuItems: Required<MenuProps>["items"] = [
    ...[
      [MENU_KEY_HOME, "dashboard.page.heading", <IconHome size="1em" />],
      [MENU_KEY_WORKFLOWS, "workflow.page.heading", <IconHierarchy3 size="1em" />],
      [MENU_KEY_CERTIFICATES, "certificate.page.heading", <IconCertificate size="1em" />],
      [MENU_KEY_ACCESSES, "access.page.heading", <IconFingerprint size="1em" />],
      [MENU_KEY_PRESETS, "preset.page.heading", <IconCodeDots size="1em" />],
      [MENU_KEY_SETTINGS, "settings.page.heading", <IconSettings size="1em" />],
    ].map(([key, label, icon]) => ({
      key: key as string,
      icon: (
        <span className="anticon scale-125" role="img">
          {icon as React.ReactNode}
        </span>
      ),
      label: t(label as string),
      onClick: () => {
        navigate(key as string);
        onSelect?.(key as string);
      },
    })),
  ];
  // Insert DNS after certificates.
  menuItems.splice(3, 0, {
    key: MENU_KEY_DNS_GROUP,
    icon: (
      <span className="anticon scale-125" role="img">
        <IconWorld size="1em" />
      </span>
    ),
    label: (
      <span className="flex min-w-0 flex-1 items-center justify-between gap-2">
        <span className="truncate">{t("dns.page.heading")}</span>
        {!collapsed && zones.length > 0 && (
          <span
            className="shrink-0 rounded-full px-1.5 text-[11px]/4 font-normal tabular-nums"
            style={{ backgroundColor: themeToken.colorFillTertiary, color: themeToken.colorTextTertiary }}
          >
            {zones.length}
          </span>
        )}
      </span>
    ),
    children: dnsChildren,
    onTitleClick: () => {
      if (location.pathname !== MENU_KEY_DNS) {
        navigate(MENU_KEY_DNS);
      }
    },
  } as NonNullable<MenuProps["items"]>[number]);

  const [menuSelectedKey, setMenuSelectedKey] = useState<string>();
  const [openKeys, setOpenKeys] = useState<string[]>(() => (location.pathname === "/dns" || location.pathname.startsWith("/dns/") ? [MENU_KEY_DNS_GROUP] : []));

  const getActiveMenuItemKey = (pathname: string): string | undefined => {
    if (pathname === MENU_KEY_DNS) {
      return MENU_KEY_DNS;
    }
    if (pathname.startsWith("/dns/")) {
      const child = (dnsChildren ?? []).find((item) => item && "key" in item && item.key === pathname);
      if (child && "key" in child) {
        return String(child.key);
      }
      // Deep links to zones outside the top entries must remain valid instead
      // of collapsing to the overview key and redirecting away.
      return pathname;
    }
    const topItems = menuItems.filter((item) => item && "key" in item && item.key !== MENU_KEY_DNS_GROUP);
    const exact = topItems.find((item) => item && "key" in item && item.key === pathname);
    if (exact && "key" in exact) return String(exact.key);
    const prefix = topItems.find((item) => item && "key" in item && item.key !== MENU_KEY_HOME && pathname.startsWith(String(item.key)));
    return prefix && "key" in prefix ? String(prefix.key) : undefined;
  };

  useEffect(() => {
    const key = getActiveMenuItemKey(location.pathname);
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setMenuSelectedKey(key);
    if (location.pathname === MENU_KEY_DNS || location.pathname.startsWith("/dns/")) {
      setOpenKeys((prev) => (prev.includes(MENU_KEY_DNS_GROUP) ? prev : [...prev, MENU_KEY_DNS_GROUP]));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [location.pathname, zones.length]);

  useEffect(() => {
    if (menuSelectedKey && menuSelectedKey !== getActiveMenuItemKey(location.pathname)) {
      navigate(menuSelectedKey);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [menuSelectedKey]);

  return (
    <div className="flex size-full min-h-0 flex-col">
      <div
        className={`flex h-[72px] w-full shrink-0 items-center overflow-hidden px-2 ${collapsed ? "justify-center" : ""}`}
        title={collapsed ? "CertDNS · 清羽证书 · 域名解析" : undefined}
      >
        <div className={`flex min-w-0 items-center ${collapsed ? "justify-center" : "w-full gap-2.5 px-1.5"}`}>
          <div className="relative size-10 shrink-0">
            <div className="absolute inset-0 rounded-xl bg-orange-500/20 blur-md" aria-hidden="true" />
            <img
              alt="CertDNS"
              className="relative size-10 rounded-xl object-cover shadow-sm ring-1 ring-black/5 dark:ring-white/10"
              src={withBasePath("/logo.svg")}
            />
          </div>
          <Show when={!collapsed}>
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <div className="flex min-w-0 items-center justify-between gap-1.5">
                <span className="truncate text-base/5 font-semibold tracking-tight">CertDNS</span>
                <AppVersion.LinkButton
                  className="shrink-0 rounded-full border border-solid px-1.5 text-[10px]/4 font-normal"
                  style={{ borderColor: themeToken.colorBorderSecondary, color: themeToken.colorTextSecondary }}
                />
              </div>
              <span className="truncate text-[11px]/4" style={{ color: themeToken.colorTextTertiary }}>
                清羽证书 · 域名解析
              </span>
            </div>
          </Show>
        </div>
      </div>
      <div className="min-h-0 w-full grow overflow-x-hidden overflow-y-auto" ref={scrollRef}>
        <Menu
          style={{ background: "transparent", borderInlineEnd: "none" }}
          inlineCollapsed={collapsed}
          items={menuItems}
          mode="inline"
          openKeys={collapsed ? undefined : openKeys}
          selectedKeys={menuSelectedKey ? [menuSelectedKey] : []}
          onOpenChange={(keys) => setOpenKeys(keys as string[])}
          onSelect={({ key }) => {
            if (key === "dns-more") {
              setShowAllZones((prev) => !prev);
              return;
            }
            setMenuSelectedKey(key);
            if (key !== MENU_KEY_DNS_GROUP) {
              onSelect?.(key);
            }
          }}
        />
      </div>
    </div>
  );
});

const SiderMenuDrawer = memo(({ trigger }: { trigger: React.ReactNode }) => {
  const { token: themeToken } = theme.useToken();

  const [siderOpen, setSiderOpen] = useState(false);
  const scrollRef = useRef<HTMLDivElement>(null);
  const savedScrollTopRef = useRef(0);

  const triggerEl = useTriggerElement(trigger, { onClick: () => setSiderOpen(true) });

  const handleClose = useCallback(() => {
    savedScrollTopRef.current = scrollRef.current?.scrollTop ?? 0;
    setSiderOpen(false);
  }, []);

  const handleAfterOpenChange = useCallback((open: boolean) => {
    if (open && scrollRef.current) {
      scrollRef.current.scrollTop = savedScrollTopRef.current;
    }
  }, []);

  return (
    <>
      {triggerEl}

      <Drawer
        afterOpenChange={handleAfterOpenChange}
        closable={false}
        open={siderOpen}
        placement="left"
        styles={{
          section: { paddingTop: themeToken.paddingSM, paddingBottom: themeToken.paddingSM },
          body: { padding: 0 },
        }}
        onClose={handleClose}
        size="min(82vw, 280px)"
      >
        <SiderMenu scrollRef={scrollRef} onSelect={handleClose} />
      </Drawer>
    </>
  );
});

export default ConsoleLayout;
