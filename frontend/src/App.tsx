import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { AppAgent } from '@/agent/AppAgent'
import { AppShell } from '@/components/layout/AppShell'
import AccountsPage from '@/pages/AccountsPage'
import AccountManagePage from '@/pages/AccountManagePage'
import DashboardPage from '@/pages/DashboardPage'
import SchedulePage from '@/pages/SchedulePage'
import AnalyticsPage from '@/pages/AnalyticsPage'
import SettingsPage from '@/pages/SettingsPage'
import StudioPage from '@/pages/StudioPage'

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route element={<AppShell />}>
          <Route index element={<DashboardPage />} />
          <Route path="/accounts" element={<AccountsPage />} />
          <Route path="/accounts/:accountId" element={<AccountManagePage />} />
          <Route path="/posts" element={<Navigate to="/studio" replace />} />
          <Route path="/schedule" element={<SchedulePage />} />
          <Route path="/analytics" element={<AnalyticsPage />} />
          <Route path="/settings" element={<SettingsPage />} />
          <Route path="/studio" element={<StudioPage />} />
        </Route>
      </Routes>
      <AppAgent />
    </BrowserRouter>
  )
}
