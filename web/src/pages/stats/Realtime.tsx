import { Row, Col, Card, Typography, Statistic, Table, Tag, Space } from 'antd';
import dayjs from 'dayjs';
import { useApiPolling } from '../../api/hooks';
import type { RealtimeStats, RouteStatus } from '../../api/types';
import { COLORS, cardStyle, pageTitleStyle } from '../../theme';

export default function StatsRealtime() {
  const { data, isLoading, isError, dataUpdatedAt } = useApiPolling<RealtimeStats>(['stats-realtime'], '/stats/realtime', 10000);
  const d = data ?? {} as RealtimeStats;
  const lastUpdated = dataUpdatedAt ? dayjs(dataUpdatedAt).format('HH:mm:ss') : '--';

  const cards = [
    { t: 'QPS', v: d.qps ?? 0, s: 'QPS', c: COLORS.primary },
    { t: 'Bid Rate', v: d.bid_rate ?? 0, s: '%', c: COLORS.success, p: 1 },
    { t: '平均延迟', v: d.avg_ms ?? 0, s: 'ms', c: COLORS.warning },
    { t: '超时率', v: d.timeout_rate ?? 0, s: '%', c: COLORS.danger, p: 1 },
    { t: '点击数', v: d.click_total ?? 0, c: COLORS.info },
    { t: '回调数', v: d.callback_total ?? 0, c: COLORS.purple },
    { t: '补量PV', v: d.supplement_pv ?? 0, c: COLORS.cyan },
  ];

  const columns = [
    { title: '路由', dataIndex: 'name', key: 'name', ellipsis: true },
    { title: 'QPS', dataIndex: 'qps', key: 'qps', width: 80, render: (v: number) => v.toLocaleString() },
    { title: 'Bid%', dataIndex: 'bid_rate', key: 'bid_rate', width: 80, render: (v: number) => `${v.toFixed(1)}%` },
    { title: '错误', dataIndex: 'errors', key: 'errors', width: 60, render: (v: number) => v > 0 ? <Tag color="red">{v}</Tag> : 0 },
    { title: '超时率', dataIndex: 'timeout_rate', key: 'timeout_rate', width: 80, render: (v: number) => <Tag color={v > 10 ? 'red' : v > 5 ? 'orange' : 'green'}>{v.toFixed(1)}%</Tag> },
  ];

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 12 }}>
        <Typography.Title level={4} style={{ ...pageTitleStyle, margin: 0 }}>实时概览</Typography.Title>
        <Space size="small">
          {isError && <Tag color="red">连接断开</Tag>}
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>最后更新: {lastUpdated}</Typography.Text>
        </Space>
      </div>
      <Row gutter={[12, 12]} style={{ marginBottom: 12 }}>
        {cards.map(c => (
          <Col xs={12} sm={6} key={c.t}>
            <Card size="small" style={cardStyle} loading={isLoading}>
              <Statistic title={c.t} value={c.v} suffix={c.s} precision={c.p} valueStyle={{ color: c.c, fontSize: 24, fontWeight: 600 }} groupSeparator="," />
            </Card>
          </Col>
        ))}
      </Row>
      <Card style={cardStyle} title="路由状态" styles={{ body: { padding: 0 } }}>
        <Table<RouteStatus> columns={columns} dataSource={d.routes ?? []} rowKey="name" size="small" pagination={false} loading={isLoading} />
      </Card>
    </div>
  );
}
