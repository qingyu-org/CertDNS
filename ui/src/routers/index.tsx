/* eslint-disable react-refresh/only-export-components -- This module exports the router and holds lazy route imports, not hot-reloadable components. */
import { lazy } from "react";
import { createHashRouter } from "react-router-dom";

import AuthLayout from "@/pages/AuthLayout";
import ConsoleLayout from "@/pages/ConsoleLayout";
import ErrorLayout from "@/pages/ErrorLayout";
import Login from "@/pages/login/Login";

const AccessList = lazy(() => import("@/pages/accesses/AccessList"));
const AccessNew = lazy(() => import("@/pages/accesses/AccessNew"));
const CertificateList = lazy(() => import("@/pages/certificates/CertificateList"));
const Dashboard = lazy(() => import("@/pages/dashboard/Dashboard"));
const DnsZoneDetail = lazy(() => import("@/pages/dns/DnsZoneDetail"));
const DnsZoneList = lazy(() => import("@/pages/dns/DnsZoneList"));
const PresetList = lazy(() => import("@/pages/presets/PresetList"));
const Settings = lazy(() => import("@/pages/settings/Settings"));
const SettingsAbout = lazy(() => import("@/pages/settings/SettingsAbout"));
const SettingsAccount = lazy(() => import("@/pages/settings/SettingsAccount"));
const SettingsAppearance = lazy(() => import("@/pages/settings/SettingsAppearance"));
const SettingsDiagnostics = lazy(() => import("@/pages/settings/SettingsDiagnostics"));
const SettingsPersistence = lazy(() => import("@/pages/settings/SettingsPersistence"));
const SettingsSSLProvider = lazy(() => import("@/pages/settings/SettingsSSLProvider"));
const WorkflowDetail = lazy(() => import("@/pages/workflows/WorkflowDetail"));
const WorkflowDetailDesign = lazy(() => import("@/pages/workflows/WorkflowDetailDesign"));
const WorkflowDetailRuns = lazy(() => import("@/pages/workflows/WorkflowDetailRuns"));
const WorkflowList = lazy(() => import("@/pages/workflows/WorkflowList"));
const WorkflowNew = lazy(() => import("@/pages/workflows/WorkflowNew"));

export const router = createHashRouter([
  {
    path: "/",
    element: <ConsoleLayout />,
    children: [
      {
        path: "/",
        element: <Dashboard />,
      },
      {
        path: "/accesses",
        element: <AccessList />,
      },
      {
        path: "/accesses/new",
        element: <AccessNew />,
      },
      {
        path: "/certificates",
        element: <CertificateList />,
      },
      {
        path: "/dns",
        element: <DnsZoneList />,
      },
      {
        path: "/dns/:zoneId",
        element: <DnsZoneDetail />,
      },
      {
        path: "/workflows",
        element: <WorkflowList />,
      },
      {
        path: "/workflows/new",
        element: <WorkflowNew />,
      },
      {
        path: "/workflows/:id",
        element: <WorkflowDetail />,
        children: [
          {
            path: "/workflows/:id/design",
            element: <WorkflowDetailDesign />,
          },
          {
            path: "/workflows/:id/runs",
            element: <WorkflowDetailRuns />,
          },
        ],
      },
      {
        path: "/presets",
        element: <PresetList />,
      },
      {
        path: "/settings",
        element: <Settings />,
        children: [
          {
            path: "/settings/account",
            element: <SettingsAccount />,
          },
          {
            path: "/settings/appearance",
            element: <SettingsAppearance />,
          },
          {
            path: "/settings/ssl-provider",
            element: <SettingsSSLProvider />,
          },
          {
            path: "/settings/persistence",
            element: <SettingsPersistence />,
          },
          {
            path: "/settings/diagnostics",
            element: <SettingsDiagnostics />,
          },
          {
            path: "/settings/about",
            element: <SettingsAbout />,
          },
        ],
      },
    ],
  },
  {
    path: "/login",
    element: <AuthLayout />,
    children: [
      {
        path: "/login",
        element: <Login />,
      },
    ],
  },
  {
    path: "*",
    element: (
      <ErrorLayout>
        <div className="flex h-screen w-full flex-col items-center justify-center">
          <div className="flex flex-wrap items-center justify-center gap-x-4 gap-y-2">
            <h1>404</h1>
            <h2>This page could not be found.</h2>
          </div>
        </div>
      </ErrorLayout>
    ),
  },
]);
