import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { IconDatabaseCog, IconHeartRateMonitor, IconInfoCircle, IconPalette, IconPlugConnected, IconUserShield } from "@tabler/icons-react";
import { Card, Menu } from "antd";

const Settings = () => {
  const location = useLocation();
  const navigate = useNavigate();

  const { t } = useTranslation();

  const menus = [
    ["account", "settings.account.tab", <IconUserShield size="1em" />],
    ["appearance", "settings.appearance.tab", <IconPalette size="1em" />],
    ["ssl-provider", "settings.sslprovider.tab", <IconPlugConnected size="1em" />],
    ["persistence", "settings.persistence.tab", <IconDatabaseCog size="1em" />],
    ["diagnostics", "settings.diagnostics.tab", <IconHeartRateMonitor size="1em" />],
    ["about", "settings.about.tab", <IconInfoCircle size="1em" />],
  ] satisfies [string, string, React.ReactElement][];
  const [menuKey, setMenuKey] = useState<string>(() => location.pathname.split("/")[2]);
  useEffect(() => {
    const subpath = location.pathname.split("/")[2];
    if (!subpath) {
      navigate("/settings/account");
      return;
    }

    setMenuKey(subpath);
  }, [location.pathname]);

  const handleMenuClick = ({ key }: { key: string }) => {
    setMenuKey(key);
    navigate(`/settings/${key}`);
  };

  return (
    <div className="px-6 py-4">
      <div className="container">
        <h1>{t("settings.page.heading")}</h1>
        <p className="mt-1 text-base text-gray-500 dark:text-gray-400">{t("settings.page.subheading")}</p>
      </div>

      <div className="container mt-4">
        <div className="hidden select-none max-lg:block">
          <Menu
            style={{ background: "transparent", borderInlineEnd: "none" }}
            mode="horizontal"
            selectedKeys={[menuKey]}
            items={menus.map(([key, label, icon]) => ({
              key,
              label: t(label),
              icon: (
                <span className="anticon scale-125" role="img">
                  {icon}
                </span>
              ),
            }))}
            onClick={handleMenuClick}
          />
        </div>

        <div className="flex h-full justify-stretch gap-x-4 overflow-hidden">
          <div className="w-[224px] shrink-0 select-none max-lg:hidden">
            <Menu
              style={{ background: "transparent", borderInlineEnd: "none" }}
              mode="vertical"
              selectedKeys={[menuKey]}
              items={menus.map(([key, label, icon]) => ({
                key,
                label: t(label),
                icon: (
                  <span className="anticon scale-125" role="img">
                    {icon}
                  </span>
                ),
              }))}
              onClick={handleMenuClick}
            />
          </div>

          <div className="w-full flex-1">
            <Card className="min-h-full max-lg:mt-4" styles={{ body: { padding: "1.5rem" } }}>
              <Outlet />
            </Card>
          </div>
        </div>
      </div>
    </div>
  );
};

export default Settings;
