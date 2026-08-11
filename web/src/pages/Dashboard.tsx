import { Row, Col, Table, Card, Typography, Tag, Statistic, Alert, Space } from 'antd';
import dayjs from 'dayjs';
import { ThunderboltOutlined, CheckCircleOutlined, ClockCircleOutlined, WarningOutlined, AimOutlined, SyncOutlined, RiseOutlined } from '@ant-design/icons';
import { useApiPolling } from '../api/hooks';
import type { RealtimeStats, RouteStatus, RouteClickStat } from '../api/types';
import { COLORS, cardStyle, pageTitleStyle } from '../theme';

export default function Dashboard() {
  const { data, isLoading, isError, dataUpdatedAt } = useApiPolling<RealtimeStats>(['dashboard-realtime'], '/stats/realtime', 10000);
  const d = data ?? {} as RealtimeStats;
  const lastUpdated = dataUpdatedAt ? dayjs(dataUpdatedAt).format('HH:mm:ss') : '--';

  const statCards = [
    { title: 'QPS', value: d.qps ?? 0, suffix: 'QPS', color: COLORS.primary, icon: <ThunderboltOutlined /> },
    { title: '竞价率', value: d.bid_rate ?? 0, suffix: '%', precision: 1, color: COLORS.success, icon: <CheckCircleOutlined /> },
    { title: '平均延迟', value: d.avg_ms ?? 0, suffix: 'ms', precision: 0, color: COLORS.warning, icon: <ClockCircleOutlined /> },
    { title: '超时率', value: d.timeout_rate ?? 0, suffix: '%', precision: 1, color: COLORS.danger, icon: <WarningOutlined /> },
    { title: '点击数', value: d.click_total ?? 0, color: COLORS.info, icon: <AimOutlined /> },
    { title: '回调数', value: d.callback_total ?? 0, color: COLORS.purple, icon: <SyncOutlined /> },
    { title: '补量PV', value: d.supplement_pv ?? 0, color: COLORS.cyan, icon: <RiseOutlined /> },
    { title: 'CTR', value: d.ctr ?? 0, suffix: '%', precision: 1, color: COLORS.success, icon: <RiseOutlined /> },
  ];

  const columns = [
    { title: '路由名称', dataIndex: 'name', key: 'name', ellipsis: true },
    { title: 'QPS', dataIndex: 'qps', key: 'qps', width: 80, sorter: (a: RouteStatus, b: RouteStatus) => a.qps - b.qps, render: (v: number) => v.toLocaleString() },
    { title: '竞价率', dataIndex: 'bid_rate', key: 'bid_rate', width: 80, render: (v: number) => `${v.toFixed(1)}%`, sorter: (a: RouteStatus, b: RouteStatus) => a.bid_rate - b.bid_rate },
    { title: '错误', dataIndex: 'errors', key: 'errors', width: 70, sorter: (a: RouteStatus, b: RouteStatus) => a.errors - b.errors, render: (v: number) => v > 0 ? <Tag color="red">{v}</Tag> : <span style={{ color: COLORS.textTertiary }}>0</span> },
    { title: '超时率', dataIndex: 'timeout_rate', key: 'timeout_rate', width: 80, sorter: (a: RouteStatus, b: RouteStatus) => a.timeout_rate - b.timeout_rate, render: (v: number) => { const c = v > 10 ? 'red' : v > 5 ? 'orange' : 'green'; return <Tag color={c}>{v.toFixed(1)}%</Tag>; } },
  ];

  const clickStats = d.route_click_stats;
  const clickCols = [
    { title: '路由', dataIndex: 'route', key: 'route', ellipsis: true },
    { title: '点击', dataIndex: 'click_total', key: 'click_total', width: 80, sorter: (a: RouteClickStat, b: RouteClickStat) => a.click_total - b.click_total, render: (v: number) => v.toLocaleString() },
    { title: '客户OK', dataIndex: 'click_weibo_ok', key: 'click_weibo_ok', width: 80, render: (v: number, r: RouteClickStat) => v > 0 ? <Tag color="green">{v}</Tag> : <span style={{ color: COLORS.textTertiary }}>0</span> },
    { title: '回调', dataIndex: 'callback_total', key: 'callback_total', width: 70, render: (v: number) => v.toLocaleString() },
    { title: '回传OK', dataIndex: 'callback_qtt_ok', key: 'callback_qtt_ok', width: 80, render: (v: number) => v > 0 ? <Tag color="green">{v}</Tag> : <span style={{ color: COLORS.textTertiary }}>0</span> },
    { title: 'CTR', dataIndex: 'ctr', key: 'ctr', width: 70, render: (v: number) => `${v.toFixed(1)}%` },
  ];

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 12 }}>
        <Typography.Title level={4} style={{ ...pageTitleStyle, margin: 0 }}>仪表盘</Typography.Title>
        <Space size="small">
          {isError && <Tag color="red">连接断开</Tag>}
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>最后更新: {lastUpdated}</Typography.Text>
        </Space>
      </div>
      <Row gutter={[12, 12]} style={{ marginBottom: 12 }}>
        {statCards.map(s => (
          <Col xs={12} sm={6} lg={3} key={s.title}>
            <Card size="small" style={cardStyle} loading={isLoading}>
              <Statistic title={s.title} value={s.value} suffix={s.suffix} precision={s.precision}
                prefix={s.icon} valueStyle={{ color: s.color, fontSize: 22, fontWeight: 600 }} groupSeparator="," />
            </Card>
          </Col>
        ))}
      </Row>
      {isError && <Alert type="error" message="数据加载失败，请检查网络后重试" style={{ marginBottom: 12 }} showIcon />}
      <Card style={{ ...cardStyle, marginBottom: 12 }} title="RTA路由状态" styles={{ header: { borderBottom: `1px solid ${COLORS.borderLight}` }, body: { padding: 0 } }}>
        <Table<RouteStatus> columns={columns} dataSource={d.routes ?? []} rowKey="name" size="small" pagination={false} loading={isLoading} scroll={{ y: 300 }} />
      </Card>
      {clickStats && clickStats.length > 0 && (
        <Card style={cardStyle} title="点击 & 转化明细" styles={{ header: { borderBottom: `1px solid ${COLORS.borderLight}` }, body: { padding: 0 } }}>
          <Table<RouteClickStat> columns={clickCols} dataSource={clickStats} rowKey="route" size="small" pagination={false} loading={isLoading} scroll={{ y: 300 }} />
        </Card>
      )}
    </div>
  );
}
