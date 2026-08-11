import { Outlet, useNavigate, useLocation } from 'react-router-dom';
import { ProLayout } from '@ant-design/pro-components';
import {
  DashboardOutlined,
  ApartmentOutlined,
  AimOutlined,
  SyncOutlined,
  BarChartOutlined,
  SettingOutlined,
  LogoutOutlined,
  FundOutlined,
  LineChartOutlined,
  SwapOutlined,
  DatabaseOutlined,
  HddOutlined,
  FileTextOutlined,
  ToolOutlined,
  TeamOutlined,
  GlobalOutlined,
  AppstoreOutlined,
  LinkOutlined,
  MonitorOutlined,
} from '@ant-design/icons';
import { Dropdown } from 'antd';
import { useAuth } from '../stores/auth';
import AiAssistant from '../components/AiAssistant';

const menuData = [
  { path: '/dashboard', name: '仪表盘', icon: <DashboardOutlined /> },
  {
    path: '/mgmt-group', name: '投放管理', icon: <ApartmentOutlined />,
    routes: [
      { path: '/customers', name: '广告主管理', icon: <TeamOutlined /> },
      { path: '/channels', name: '媒体管理', icon: <GlobalOutlined /> },
      { path: '/products', name: '产品管理', icon: <AppstoreOutlined /> },
      { path: '/plans', name: '投放计划', icon: <FundOutlined /> },
      { path: '/delivery-links', name: '投放链接', icon: <LinkOutlined /> },
    ],
  },
  {
    path: '/tracking-group', name: '数据追踪', icon: <AimOutlined />,
    routes: [
      { path: '/clicks', name: '点击记录', icon: <AimOutlined /> },
      { path: '/callbacks', name: '转化回调', icon: <SyncOutlined /> },
    ],
  },
  {
    path: '/stats-group', name: '统计分析', icon: <BarChartOutlined />,
    routes: [
      { path: '/statistics/realtime', name: '实时概览', icon: <DashboardOutlined /> },
      { path: '/statistics/funnel', name: '转化漏斗', icon: <SwapOutlined /> },
      { path: '/statistics/trend', name: '趋势分析', icon: <LineChartOutlined /> },
      { path: '/statistics/compare', name: '路由对比', icon: <BarChartOutlined /> },
    ],
  },
  {
    path: '/settings-group', name: '系统设置', icon: <SettingOutlined />,
    routes: [
      { path: '/settings/config', name: '全局配置', icon: <ToolOutlined /> },
      { path: '/settings/exposure', name: '曝光配置', icon: <LineChartOutlined /> },
      { path: '/settings/redis', name: 'Redis状态', icon: <DatabaseOutlined /> },
      { path: '/settings/disk', name: '磁盘监控', icon: <HddOutlined /> },
      { path: '/settings/monitor', name: '实时监控', icon: <MonitorOutlined /> },
      { path: '/settings/logs', name: '操作日志', icon: <FileTextOutlined /> },
    ],
  },
];

export default function MainLayout() {
  const navigate = useNavigate();
  const location = useLocation();
  const { username, logout } = useAuth();

  const handleLogout = () => {
    logout();
    navigate('/login', { replace: true });
  };

  return (
    <ProLayout
      title="RTA Gateway"
      logo={false}
      layout="mix"
      fixedHeader
      fixSiderbar
      location={{ pathname: location.pathname }}
      menu={{ type: 'sub' }}
      menuDataRender={() => menuData as any}
      menuItemRender={(item, dom) => (
        <div onClick={() => item.path && navigate(item.path)}>{dom}</div>
      )}
      avatarProps={{
        title: username || '管理员',
        size: 'small',
        render: (_, dom) => (
          <Dropdown menu={{
            items: [{ key: 'logout', label: '退出登录', icon: <LogoutOutlined />, onClick: handleLogout }],
          }}>
            <div style={{ cursor: 'pointer' }}>{dom}</div>
          </Dropdown>
        ),
      }}
    >
      <div style={{ padding: '16px 24px', minHeight: 'calc(100vh - 56px)' }}>
        <Outlet />
      </div>
      <AiAssistant />
    </ProLayout>
  );
}
