import "reflect-metadata";
import { Suspense, useEffect, useState } from "react";
import { RouterProvider } from "react-router-dom";
import {
  IconCheck,
  IconChevronDown,
  IconChevronRight,
  IconCircleCheckFilled,
  IconCircleXFilled,
  IconExclamationCircleFilled,
  IconEye,
  IconEyeOff,
  IconInfoCircleFilled,
  IconSearch,
  IconX,
} from "@tabler/icons-react";
import { App, ConfigProvider, Empty, Spin, type ThemeConfig, theme } from "antd";

import { useBrowserTheme } from "@/hooks";
import { useAntdLocale, useDayjsLocale, useZodLocale } from "@/i18n";
import { router } from "@/routers";

const antdThemesMap: Record<string, ThemeConfig> = {
  ["light"]: { algorithm: theme.defaultAlgorithm },
  ["dark"]: { algorithm: theme.darkAlgorithm },
};

/**
 * Ant Design derives pastel status backgrounds from the seed colors with a
 * color generator that produces muddy, low-contrast tones for the GitHub-like
 * palette used here (for example success becomes a grey-green in light mode).
 * Keep the brand seeds and override the semantic surface tokens explicitly so
 * status tags, alerts and badges stay readable in both themes.
 */
const semanticColorTokensMap: Record<"light" | "dark", NonNullable<ThemeConfig["token"]>> = {
  light: {
    colorSuccessBg: "#dafbe1",
    colorSuccessBgHover: "#b7ebc2",
    colorSuccessBorder: "#aceebb",
    colorSuccessBorderHover: "#7bdc93",
    colorSuccessText: "#116329",
    colorSuccessTextHover: "#116329",
    colorSuccessTextActive: "#073d19",
    colorWarningBg: "#fff8c5",
    colorWarningBgHover: "#ffefb0",
    colorWarningBorder: "#eac54f",
    colorWarningBorderHover: "#d4a72c",
    colorWarningText: "#7d4e00",
    colorWarningTextHover: "#7d4e00",
    colorWarningTextActive: "#5c3800",
    colorErrorBg: "#ffebe9",
    colorErrorBgHover: "#ffd8d4",
    colorErrorBorder: "#ffb3ad",
    colorErrorBorderHover: "#ff8f8a",
    colorErrorText: "#b42318",
    colorErrorTextHover: "#9a1c12",
    colorErrorTextActive: "#7a140c",
    colorInfoBg: "#ddf4ff",
    colorInfoBgHover: "#c7e9ff",
    colorInfoBorder: "#80ccff",
    colorInfoBorderHover: "#60b8ff",
    colorInfoText: "#0550ae",
    colorInfoTextHover: "#0969da",
    colorInfoTextActive: "#033d82",
    colorPrimaryBg: "#fff3e6",
    colorPrimaryBorder: "#ffbd87",
    colorPrimaryText: "#b43e00",
  },
  dark: {
    colorSuccessBg: "#12261e",
    colorSuccessBgHover: "#183323",
    colorSuccessBorder: "#2b5a3a",
    colorSuccessBorderHover: "#3a764d",
    colorSuccessText: "#56d364",
    colorSuccessTextHover: "#7ee787",
    colorSuccessTextActive: "#3fb950",
    colorWarningBg: "#2a2110",
    colorWarningBgHover: "#382c14",
    colorWarningBorder: "#5c4813",
    colorWarningBorderHover: "#7a6019",
    colorWarningText: "#e3b341",
    colorWarningTextHover: "#f2cc60",
    colorWarningTextActive: "#d29922",
    colorErrorBg: "#2d1517",
    colorErrorBgHover: "#3a1b1e",
    colorErrorBorder: "#6e2424",
    colorErrorBorderHover: "#8f3030",
    colorErrorText: "#ff7b72",
    colorErrorTextHover: "#ffa198",
    colorErrorTextActive: "#f85149",
    colorInfoBg: "#121d2f",
    colorInfoBgHover: "#18263c",
    colorInfoBorder: "#1f3b66",
    colorInfoBorderHover: "#2b4f86",
    colorInfoText: "#79c0ff",
    colorInfoTextHover: "#a5d6ff",
    colorInfoTextActive: "#58a6ff",
    colorPrimaryBg: "#3a1c0a",
    colorPrimaryBorder: "#7a3b12",
    colorPrimaryText: "#ffa657",
  },
};

const RootApp = () => {
  const { theme: browserTheme } = useBrowserTheme();

  const [antdTheme, setAntdTheme] = useState(antdThemesMap[browserTheme]);
  const antdLocale = useAntdLocale();
  useDayjsLocale();
  useZodLocale();

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setAntdTheme(antdThemesMap[browserTheme]);

    const root = window.document.documentElement;
    root.classList.remove("light", "dark");
    root.classList.add(browserTheme);
  }, [browserTheme]);

  return (
    <ConfigProvider
      locale={antdLocale}
      theme={{
        ...antdTheme,
        token: {
          /* @see global.css, YOU MUST MODIFY BOTH DEFINITIONS AT THE SAME TIME! */
          colorBgBase: browserTheme === "dark" ? "#17191c" : "#ffffff",
          colorTextBase: browserTheme === "dark" ? "#fafaf9" : "#141414",
          colorPrimary: browserTheme === "dark" ? "#f97316" : "#ea580c",
          colorLink: browserTheme === "dark" ? "#f97316" : "#ea580c",
          colorInfo: browserTheme === "dark" ? "#79c0ff" : "#0969da",
          colorSuccess: browserTheme === "dark" ? "#56d364" : "#1a7f37",
          colorWarning: browserTheme === "dark" ? "#e3b341" : "#b45309",
          colorError: browserTheme === "dark" ? "#ff7b72" : "#d1242f",
          colorTextSecondary: browserTheme === "dark" ? "#b1bac4" : "#57606a",
          colorTextTertiary: browserTheme === "dark" ? "#8b949e" : "#6e7781",
          ...semanticColorTokensMap[browserTheme === "dark" ? "dark" : "light"],
          borderRadius: 8,
          borderRadiusLG: 12,
          borderRadiusSM: 6,

          /* @see https://tailwindcss.com/docs/responsive-design#overview */
          screenXS: 30 * 16,
          screenXSMin: 30 * 16,
          screenXSMax: 40 * 16 - 1,
          screenSM: 40 * 16,
          screenSMMin: 40 * 16,
          screenSMMax: 48 * 16 - 1,
          screenMD: 48 * 16,
          screenMDMin: 48 * 16,
          screenMDMax: 64 * 16 - 1,
          screenLG: 64 * 16,
          screenLGMin: 64 * 16,
          screenLGMax: 80 * 16 - 1,
          screenXL: 80 * 16,
          screenXLMin: 80 * 16,
          screenXLMax: 96 * 16 - 1,
          screenXXL: 96 * 16,
          screenXXLMin: 96 * 16,
          padding: 16,
          paddingXS: 8,
          paddingXXS: 6,
        },
        components: {
          Layout: {
            ...antdTheme?.components?.Layout,
            bodyBg: "transparent",
            headerBg: "transparent",
            siderBg: "transparent",
          },
          Dropdown: {
            ...antdTheme?.components?.Dropdown,
            paddingBlock: 9,
          },
          Form: {
            ...antdTheme?.components?.Form,
            itemMarginBottom: 28,
          },
          Menu: {
            ...antdTheme?.components?.Menu,
            activeBarBorderWidth: 0,
            itemBorderRadius: 10,
            itemHeight: 40,
            itemMarginBlock: 2,
            itemMarginInline: 8,
            subMenuItemBg: "transparent",
          },
          Table: {
            ...antdTheme?.components?.Table,
            headerBg: "transparent",
            headerSortActiveBg: "transparent",
            headerSortHoverBg: "transparent",
            bodySortBg: "transparent",
            fixedHeaderSortActiveBg: "transparent",
          },
        },
      }}
      alert={{
        closeIcon: <IconX size="1.25em" />,
        errorIcon: <IconCircleXFilled size="1em" />,
        infoIcon: <IconInfoCircleFilled size="1em" />,
        successIcon: <IconCircleCheckFilled size="1em" />,
        warningIcon: <IconExclamationCircleFilled size="1em" />,
      }}
      collapse={{
        expandIcon: (panelProps) => {
          if (panelProps.showArrow != void 0 && !panelProps.showArrow) return void 0;
          return panelProps.isActive ? <IconChevronDown size="1.25em" /> : <IconChevronRight size="1.25em" />;
        },
      }}
      drawer={{
        closeIcon: <IconX size="1.25em" />,
      }}
      empty={{
        image: Empty.PRESENTED_IMAGE_SIMPLE,
      }}
      inputPassword={{
        iconRender: (visible) => {
          return visible ? <IconEye size="1.25em" /> : <IconEyeOff size="1.25em" />;
        },
      }}
      inputSearch={{
        searchIcon: <IconSearch size="1.25em" />,
      }}
      modal={{
        closeIcon: <IconX size="1.25em" />,
      }}
      notification={{
        closeIcon: <IconX size="1.25em" />,
      }}
      select={{
        menuItemSelectedIcon: <IconCheck size="1.25em" />,
        removeIcon: <IconX size="1.25em" />,
      }}
    >
      <App>
        <Suspense
          fallback={
            <div className="flex h-screen w-full items-center justify-center">
              <Spin size="large" />
            </div>
          }
        >
          <RouterProvider router={router} />
        </Suspense>
      </App>
    </ConfigProvider>
  );
};

export default RootApp;
