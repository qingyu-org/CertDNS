import path from "node:path";

import tailwindcssPlugin from "@tailwindcss/vite";
import legacyPlugin from "@vitejs/plugin-legacy";
import reactPlugin from "@vitejs/plugin-react";
import fs from "fs-extra";
import { defineConfig } from "vite";

import preserveFilesPlugin from "./scripts/vite/plugins/preserve-files-plugin";

export default defineConfig(({ command }) => {
  let appVersion = process.env.VITE_APP_VERSION;
  if (appVersion) {
    console.info("[qingyu-certdns] AppVersion is " + appVersion);
  } else {
    try {
      const content = fs.readFileSync(path.resolve(import.meta.dirname, "../internal/app/app.go"), "utf-8");
      const matches = content.match(/AppVersion\s+=\s+"(.+?)"/);
      if (matches) {
        appVersion = matches[1];
        if (command === "serve") {
          appVersion += "-dev";
        }
        console.info("[qingyu-certdns] AppVersion is " + appVersion);
      } else {
        throw new Error("`AppVersion` not found in '/internal/app/app.go'");
      }
    } catch (err) {
      throw new Error("Could not read app version: " + (err as Error).message);
    }
  }

  return {
    base: "./",
    define: {
      __APP_VERSION__: JSON.stringify(appVersion),
    },
    build: {
      rolldownOptions: {
        output: {
          manualChunks(id) {
            if (id.includes("/src/i18n/")) {
              return "locales";
            }
            if (!id.includes("node_modules")) {
              return;
            }
            if (id.includes("@flowgram.ai")) {
              return "flowgram";
            }
            if (id.includes("@codemirror") || id.includes("@uiw") || id.includes("@lezer")) {
              return "codemirror";
            }
            if (id.includes("@tabler/icons-react")) {
              return "icons";
            }
            if (id.includes("/node_modules/antd/es/")) {
              const component = id.split("/node_modules/antd/es/")[1].split("/")[0];
              return `antd-${component}`;
            }
            if (id.includes("antd") || id.includes("@ant-design") || id.includes("/rc-") || id.includes("cssinjs")) {
              return "antd-common";
            }
            if (id.includes("react") || id.includes("scheduler")) {
              return "react";
            }
            return "vendor";
          },
        },
      },
    },
    plugins: [
      reactPlugin({}),
      legacyPlugin({
        targets: ["defaults", "not IE 11"],
        modernTargets: "chrome>=111, firefox>=113, safari>=15.4",
        polyfills: true,
        modernPolyfills: true,
        renderLegacyChunks: false,
        renderModernChunks: true,
      }),
      tailwindcssPlugin({}),
      preserveFilesPlugin({
        files: ["dist/.gitkeep"],
      }),
    ],
    resolve: {
      alias: {
        "@": path.resolve(import.meta.dirname, "./src"),
      },
    },
    server: {
      proxy: {
        "/api": "http://127.0.0.1:8090",
      },
    },
  };
});
