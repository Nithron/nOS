import { createBrowserRouter, RouterProvider, Navigate, Outlet } from 'react-router-dom'
import { AppShell } from './components/layout/AppShell'
import { useAppliedTheme } from './api/appearance'
import { Dashboard } from './pages/Dashboard'
import { Storage } from './pages/Storage'
import { SharesList } from './pages/SharesList'
import { ShareDetails } from './pages/ShareDetails'
import { AppCatalog } from './pages/AppCatalog'
import { AppInstallWizard } from './pages/AppInstallWizard'
import { AppDetails } from './pages/AppDetails'
import { Settings } from './pages/Settings'
import { Users } from './pages/Users'
import SettingsSchedules from './routes/settings/schedules'
import SettingsNotifications from './pages/SettingsNotifications'
import { Remote } from './pages/Remote'
import { Groups } from './pages/Groups'
import { ApiTokens } from './pages/ApiTokens'
import { SettingsTransfer } from './pages/SettingsTransfer'
import { AuditLog } from './pages/AuditLog'
import { Login } from './pages/Login'
import { NetworkSettings } from './pages/NetworkSettings'
import { RemoteAccessWizard } from './pages/RemoteAccessWizard'
import { TwoFactorSettings } from './pages/TwoFactorSettings'
import { PoolsCreate } from './pages/PoolsCreate'
import { PoolDetails } from './pages/PoolDetails'
import Updates from './pages/Updates'
import SettingsSync from './pages/SettingsSync'
import SyncDevices from './pages/SyncDevices'
import SyncActivity from './pages/SyncActivity'
import SyncConflicts from './pages/SyncConflicts'
import SyncSharing from './pages/SyncSharing'
import Setup from './pages/Setup'
import Snapshots from './pages/Snapshots'
import BackupSchedules from './pages/BackupSchedules'
import MonitoringDashboard from './pages/MonitoringDashboard'
import { Health } from './pages/Health'
import SystemHealth from './pages/health/SystemHealth'
import DiskHealth from './pages/health/DiskHealth'
import { GlobalNoticeProvider, useGlobalNotice } from './lib/globalNotice'
import Banner from './components/Banner'
import HelpProxy from './pages/HelpProxy'
import NetworkKeep from './pages/NetworkKeep'
import { NotFound } from './pages/NotFound'
import { AuthProvider, AuthGuard } from './lib/auth'

// ============================================================================
// Root Layout with Auth Provider
// ============================================================================

function RootLayout() {
  const { notice } = useGlobalNotice()
  
  return (
    <AuthProvider>
      <div className="min-h-screen">
        {notice && (
          <Banner
            variant={notice.kind}
            title={notice.title}
            message={notice.message}
            action={notice.action}
          />
        )}
        <Outlet />
      </div>
    </AuthProvider>
  )
}

// ============================================================================
// Protected Layout Component
// ============================================================================

// The administrator's theme, once signed in (the setting needs a session).
function AppliedTheme() {
  useAppliedTheme()
  return null
}

function ProtectedLayout() {
  return (
    <AuthGuard requireAuth={true}>
      <AppShell>
        <AppliedTheme />
        <Outlet />
      </AppShell>
    </AuthGuard>
  )
}

// ============================================================================
// Setup Guard Component
// ============================================================================

// ============================================================================
// Router Configuration
// ============================================================================

const router = createBrowserRouter([
  {
    path: '/',
    element: <RootLayout />,
    children: [
      {
        path: '/',
        element: <ProtectedLayout />,
        children: [
          { index: true, element: <Dashboard /> },
          { path: 'storage', element: <Storage /> },
          { path: 'shares', element: <SharesList /> },
          { path: 'shares/new', element: <ShareDetails /> },
          { path: 'shares/:name', element: <ShareDetails /> },
          { path: 'apps', element: <AppCatalog /> },
          { path: 'apps/install/:id', element: <AppInstallWizard /> },
          { path: 'apps/:id', element: <AppDetails /> },
          { 
            path: 'health', 
            element: <Health />,
            children: [
              { path: 'system', element: <SystemHealth /> },
              { path: 'disk', element: <DiskHealth /> },
            ]
          },
          { path: 'settings', element: <Settings /> },
          { path: 'settings/users', element: <Users /> },
          { path: 'settings/groups', element: <Groups /> },
          { path: 'settings/tokens', element: <ApiTokens /> },
          { path: 'settings/transfer', element: <SettingsTransfer /> },
          { path: 'settings/audit', element: <AuditLog /> },
          { path: 'settings/schedules', element: <SettingsSchedules /> },
          { path: 'settings/notifications', element: <SettingsNotifications /> },
          { path: 'settings/updates', element: <Updates /> },
          { path: 'settings/network', element: <NetworkSettings /> },
          { path: 'backup/snapshots', element: <Snapshots /> },
          { path: 'backup/schedules', element: <BackupSchedules /> },
          { path: 'monitor', element: <MonitoringDashboard /> },
          { path: 'settings/network/wizard', element: <RemoteAccessWizard /> },
          { path: 'settings/2fa', element: <TwoFactorSettings /> },
          { path: 'settings/sync', element: <SettingsSync /> },
          { path: 'settings/sync/devices', element: <SyncDevices /> },
          { path: 'settings/sync/activity', element: <SyncActivity /> },
          { path: 'settings/sync/conflicts', element: <SyncConflicts /> },
          { path: 'settings/sync/sharing', element: <SyncSharing /> },
          { path: 'backup/remote', element: <Remote /> },
          { path: 'remote', element: <Navigate to="/backup/remote" replace /> },
          { path: 'storage/create', element: <PoolsCreate /> },
          { path: 'storage/:id', element: <PoolDetails /> },
          // Redirect old schedules route to new location
          { path: 'schedules', element: <Navigate to="/settings/schedules" replace /> },
        ],
      },
      {
        path: '/login',
        element: (
          // The auth provider sends a first boot to /setup (pre-v1 issue
          // 115: a guard here and the page asked again).
          <Login />
        ),
      },
      {
        path: '/setup',
        element: <Setup />,
      },
      {
        path: '/help/proxy',
        element: <HelpProxy />,
      },
      {
        // Opened at a new address to keep it: no session there (pre-v1 found 131).
        path: '/network/keep',
        element: <NetworkKeep />,
      },
      {
        path: '*',
        element: <NotFound />,
      },
    ],
  },
])

// ============================================================================
// Main App Component
// ============================================================================

export default function App() {
  return (
    <GlobalNoticeProvider>
      <RouterProvider router={router} />
    </GlobalNoticeProvider>
  )
}