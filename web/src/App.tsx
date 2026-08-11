import { Routes, Route, Navigate } from 'react-router-dom';
import type { ReactNode } from 'react';
import { useAuth } from './stores/auth';
import MainLayout from './layouts/MainLayout';
import Login from './pages/Login';
import Dashboard from './pages/Dashboard';
import Customers from './pages/Customers';
import Channels from './pages/Channels';
import Products from './pages/Products';
import Plans from './pages/Plans';
import DeliveryLinks from './pages/DeliveryLinks';
import Clicks from './pages/Clicks';
import Callbacks from './pages/Callbacks';
import PlanDetail from './pages/PlanDetail';
import StatsRealtime from './pages/stats/Realtime';
import StatsFunnel from './pages/stats/Funnel';
import StatsTrend from './pages/stats/Trend';
import StatsCompare from './pages/stats/Compare';
import SettingsConfig from './pages/settings/Config';
import SettingsExposure from './pages/settings/Exposure';
import SettingsRedis from './pages/settings/Redis';
import SettingsDisk from './pages/settings/Disk';
import SettingsLogs from './pages/settings/Logs';
import SettingsMonitor from './pages/settings/Monitor';

function ProtectedRoute({ children }: { children: ReactNode }) {
  const { isAuthenticated } = useAuth();
  if (!isAuthenticated) return <Navigate to="/login" replace />;
  return <>{children}</>;
}

function PublicRoute({ children }: { children: ReactNode }) {
  const { isAuthenticated } = useAuth();
  if (isAuthenticated) return <Navigate to="/dashboard" replace />;
  return <>{children}</>;
}

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<PublicRoute><Login /></PublicRoute>} />
      <Route path="/" element={<ProtectedRoute><MainLayout /></ProtectedRoute>}>
        <Route index element={<Navigate to="/dashboard" replace />} />
        <Route path="dashboard" element={<Dashboard />} />
        <Route path="customers" element={<Customers />} />
        <Route path="channels" element={<Channels />} />
        <Route path="products" element={<Products />} />
        <Route path="plans" element={<Plans />} />
        <Route path="delivery-links" element={<DeliveryLinks />} />
        <Route path="clicks" element={<Clicks />} />
        <Route path="callbacks" element={<Callbacks />} />
        <Route path="plan/:id" element={<PlanDetail />} />
        <Route path="statistics/realtime" element={<StatsRealtime />} />
        <Route path="statistics/funnel" element={<StatsFunnel />} />
        <Route path="statistics/trend" element={<StatsTrend />} />
        <Route path="statistics/compare" element={<StatsCompare />} />
        <Route path="settings/config" element={<SettingsConfig />} />
        <Route path="settings/exposure" element={<SettingsExposure />} />
        <Route path="settings/redis" element={<SettingsRedis />} />
        <Route path="settings/disk" element={<SettingsDisk />} />
        <Route path="settings/logs" element={<SettingsLogs />} />
        <Route path="settings/monitor" element={<SettingsMonitor />} />
      </Route>
      <Route path="*" element={<Navigate to="/dashboard" replace />} />
    </Routes>
  );
}
