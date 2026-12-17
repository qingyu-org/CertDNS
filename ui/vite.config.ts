import path from "node:path";

import tailwindcssPlugin from "@tailwindcss/vite";
import legacyPlugin from "@vitejs/plugin-legacy";
import reactPlugin from "@vitejs/plugin-react";
import fs from "fs-extra";
import { defineConfig } from "vite";

import preserveFilesPlugin from "./scripts/vite/plugins/preserve-files-plugin.ts";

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
          codeSplitting: {
            groups: [
              { name: "locales-shared", test: /\/src\/i18n\/resources\/utils/, priority: 45 },
              { name: "locales-en", test: /\/src\/i18n\/resources\/en\//, priority: 40 },
              { name: "locales-zh", test: /\/src\/i18n\/resources\/zh\//, priority: 40 },
              { name: "i18n", test: (id) => id.includes("/src/i18n/") || id.includes("i18next"), priority: 35 },
              {
                name: (id) => {
                  const pkg = id.split("@flowgram.ai/")[1]?.split("/")[0] ?? "runtime";
                  if (["core", "fixed-layout-core", "free-layout-core", "renderer", "document"].includes(pkg)) {
                    return `flowgram-${pkg}`;
                  }
                  return "flowgram-plugins";
                },
                debugName: "flowgram",
                test: /@flowgram\.ai\//,
                priority: 30,
              },
              { name: "codemirror", test: /@codemirror|@uiw|@lezer/, priority: 30 },
              { name: "icons", test: /@tabler\/icons-react/, priority: 30 },
              { name: "zod", test: /zod/, priority: 30 },
              {
                name: (id) => {
                  const component = id.split("/node_modules/antd/es/")[1]?.split("/")[0] ?? "common";
                  return `antd-${component}`;
                },
                debugName: "antd-es",
                test: /\/node_modules\/antd\/es\//,
                priority: 28,
              },
              {
                name: "antd-common",
                test: /antd|@ant-design|\/rc-|@rc-component|cssinjs/,
                priority: 25,
              },
              { name: "react", test: /react|scheduler/, priority: 20 },
              { name: "luxon", test: /luxon/, priority: 20 },
              { name: "x509", test: /@peculiar|asn1js|pkijs/, priority: 20 },
              { name: "pocketbase", test: /pocketbase/, priority: 20 },
              { name: "yaml", test: /\/node_modules\/yaml\//, priority: 20 },
              { name: "immer", test: /immer/, priority: 20 },
              { name: "cron-parser", test: /cron-parser/, priority: 20 },
              { name: "vendor", test: /node_modules/, priority: 10 },
            ],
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
