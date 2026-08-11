import { Row, Col, Card, Typography, Tag, Progress, Table, Alert, Statistic } from 'antd';
import {
  CheckCircleOutlined, WarningOutlined, CloseCircleOutlined, ThunderboltOutlined,
  CodeOutlined, DatabaseOutlined, HddOutlined, CloudServerOutlined,
} from '@ant-design/icons';
import { useApiPolling } from '../../api/hooks';
import type { MonitorData } from '../../api/types';
import { COLORS, cardStyle, pageTitleStyle } from '../../theme';

export default function SettingsMonitor() {
  const { data, isLoading } = useApiPolling<MonitorData>(['sys-monitor'], '/system/monitor', 3000);
  const d = data ?? ({} as MonitorData);
  const t = d.thresholds ?? { goroutines: {warn:0,critical:0}, mem_mb: {warn:0,critical:0}, fd: {warn:0,critical:0}, qps: {warn:0,critical:0}, load: {warn:0,critical:0}, mysql_conn: {warn:0,critical:0} };

  const statusIcon = d.status === 'ok' ? <CheckCircleOutlined /> : d.status === 'warning' ? <WarningOutlined /> : <CloseCircleOutlined />;
  const statusColor = d.status === 'ok' ? COLORS.success : d.status === 'warning' ? COLORS.warning : COLORS.danger;

  // 指标行渲染辅助
  const metricRow = (label: string, value: string | number, warn: number, crit: number, unit?: string) => {
    const numVal = typeof value === 'number' ? value : parseFloat(value);
    const pct = crit > 0 ? Math.min((numVal / crit) * 100, 100) : 0;
    const color = numVal >= crit ? COLORS.danger : numVal >= warn ? COLORS.warning : COLORS.success;
    return (
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', padding: '6px 0', borderBottom: `1px solid ${COLORS.borderLight}` }}>
        <span style={{ color: COLORS.textSecondary, fontSize: 13 }}>{label}</span>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <Progress percent={pct} size="small" style={{ width: 80 }} strokeColor={color} showInfo={false} />
          <span style={{ fontWeight: 600, color: color, minWidth: 70, textAlign: 'right' }}>
            {typeof value === 'number' ? value.toLocaleString() : value}{unit}
          </span>
        </div>
      </div>
    );
  };

  const systemMetrics = [
    { label: 'QPS', value: d.qps ?? 0, warn: t.qps?.warn ?? 15000, crit: t.qps?.critical ?? 20000, unit: '' },
    { label: 'Goroutines', value: d.goroutines ?? 0, warn: t.goroutines?.warn ?? 1000, crit: t.goroutines?.critical ?? 3000, unit: '' },
    { label: '内存分配 (MB)', value: d.mem_alloc_mb ?? 0, warn: t.mem_mb?.warn ?? 2048, crit: t.mem_mb?.critical ?? 4096, unit: '' },
    { label: 'FD 数量', value: d.fd_count ?? 0, warn: t.fd?.warn ?? 5000, crit: t.fd?.critical ?? 20000, unit: '' },
    { label: 'Load (1min)', value: d.load_avg_1 ?? 0, warn: t.load?.warn ?? 3.0, crit: t.load?.critical ?? 3.8, unit: '' },
  ];

  const redisHitRate = d.redis && d.redis.pool_hits + d.redis.pool_misses > 0
    ? ((d.redis.pool_hits / (d.redis.pool_hits + d.redis.pool_misses)) * 100).toFixed(1)
    : 'N/A';

  return (
    <div>
      <Typography.Title level={4} style={pageTitleStyle}>实时监控</Typography.Title>

      {d.warnings && d.warnings.length > 0 && (
        <Alert
          type={d.status === 'critical' ? 'error' : 'warning'}
          message={d.status === 'critical' ? '系统告警' : '系统预警'}
          description={d.warnings.map((w, i) => <div key={i}>• {w}</div>)}
          showIcon
          style={{ marginBottom: 12 }}
        />
      )}

      {/* 状态卡片 */}
      <Row gutter={[12, 12]} style={{ marginBottom: 12 }}>
        <Col xs={12} sm={6}>
          <Card size="small" style={cardStyle} loading={isLoading}>
            <Statistic title="整体状态" value={d.status ?? '...'} prefix={statusIcon}
              valueStyle={{ color: statusColor, fontSize: 20, fontWeight: 600 }} />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card size="small" style={cardStyle} loading={isLoading}>
            <Statistic title="QPS" value={d.qps ?? 0} suffix={`/ ${t.qps?.critical ?? '∞'}`}
              prefix={<ThunderboltOutlined />} valueStyle={{ color: COLORS.primary, fontSize: 26, fontWeight: 600 }} />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card size="small" style={cardStyle} loading={isLoading}>
            <Statistic title="Goroutines" value={d.goroutines ?? 0}
              prefix={<CodeOutlined />} valueStyle={{ color: (d.goroutines ?? 0) >= (t.goroutines?.critical ?? 9999) ? COLORS.danger : (d.goroutines ?? 0) >= (t.goroutines?.warn ?? 9999) ? COLORS.warning : COLORS.success, fontSize: 26, fontWeight: 600 }} />
          </Card>
        </Col>
        <Col xs={12} sm={6}>
          <Card size="small" style={cardStyle} loading={isLoading}>
            <Statistic title="内存 (MB)" value={d.mem_alloc_mb ?? 0} suffix={`/ ${t.mem_mb?.critical ?? '∞'}`}
              valueStyle={{ color: (d.mem_alloc_mb ?? 0) >= (t.mem_mb?.critical ?? 9999) ? COLORS.danger : (d.mem_alloc_mb ?? 0) >= (t.mem_mb?.warn ?? 9999) ? COLORS.warning : COLORS.success, fontSize: 26, fontWeight: 600 }} />
          </Card>
        </Col>
      </Row>

      {/* 指标详情 */}
      <Row gutter={[12, 12]}>
        {/* 左列: 系统指标 */}
        <Col xs={24} lg={12}>
          <Card style={{ ...cardStyle, marginBottom: 12 }} title={<span style={{ display: 'flex', alignItems: 'center', gap: 6 }}><CloudServerOutlined /> 系统指标</span>}
            styles={{ header: { borderBottom: `1px solid ${COLORS.borderLight}` } }}>
            {systemMetrics.map(m => metricRow(m.label, m.value, m.warn, m.crit, m.unit))}
            <div style={{ display: 'flex', justifyContent: 'space-between', padding: '6px 0' }}>
              <span style={{ color: COLORS.textSecondary, fontSize: 13 }}>GC 暂停 (ms)</span>
              <span style={{ fontWeight: 600, color: (d.gc_pause_ms ?? 0) > 10 ? COLORS.warning : COLORS.success }}>{(d.gc_pause_ms ?? 0).toFixed(2)}</span>
            </div>
            <div style={{ display: 'flex', justifyContent: 'space-between', padding: '6px 0' }}>
              <span style={{ color: COLORS.textSecondary, fontSize: 13 }}>GC 次数</span>
              <span style={{ fontWeight: 600 }}>{d.gc_count ?? 0}</span>
            </div>
            <div style={{ display: 'flex', justifyContent: 'space-between', padding: '6px 0' }}>
              <span style={{ color: COLORS.textSecondary, fontSize: 13 }}>CPU 核心数</span>
              <span style={{ fontWeight: 600 }}>{d.cpu_cores ?? 0}</span>
            </div>
            <div style={{ display: 'flex', justifyContent: 'space-between', padding: '6px 0' }}>
              <span style={{ color: COLORS.textSecondary, fontSize: 13 }}>Load (5/15min)</span>
              <span style={{ fontWeight: 600 }}>{(d.load_avg_5 ?? 0).toFixed(2)} / {(d.load_avg_15 ?? 0).toFixed(2)}</span>
            </div>
          </Card>
        </Col>

        {/* 右列: 依赖状态 */}
        <Col xs={24} lg={12}>
          {/* Redis */}
          <Card style={{ ...cardStyle, marginBottom: 12 }} title={<span style={{ display: 'flex', alignItems: 'center', gap: 6 }}><DatabaseOutlined /> Redis</span>}
            styles={{ header: { borderBottom: `1px solid ${COLORS.borderLight}` } }}>
            {metricRow('连接客户端', d.redis?.connected_clients ?? 0, 150, 200)}
            {metricRow('使用内存 (MB)', d.redis?.used_memory_mb ?? 0, 1024, 1800)}
            {metricRow('连接池大小', d.redis?.pool_size ?? 0, 150, 200)}
            <div style={{ display: 'flex', justifyContent: 'space-between', padding: '6px 0' }}>
              <span style={{ color: COLORS.textSecondary, fontSize: 13 }}>连接池命中率</span>
              <Tag color={redisHitRate === 'N/A' ? 'default' : parseFloat(redisHitRate) > 95 ? 'green' : 'orange'}>{redisHitRate === 'N/A' ? 'N/A' : `${redisHitRate}%`}</Tag>
            </div>
          </Card>

          {/* MySQL */}
          <Card style={{ ...cardStyle, marginBottom: 12 }} title={<span style={{ display: 'flex', alignItems: 'center', gap: 6 }}><DatabaseOutlined /> MySQL</span>}
            styles={{ header: { borderBottom: `1px solid ${COLORS.borderLight}` } }}>
            {metricRow('活跃连接', d.mysql?.open_conns ?? 0, (t.mysql_conn?.warn ?? 40), (t.mysql_conn?.critical ?? 48))}
            {metricRow('使用中连接', d.mysql?.in_use ?? 0, 30, 45)}
            <div style={{ display: 'flex', justifyContent: 'space-between', padding: '6px 0' }}>
              <span style={{ color: COLORS.textSecondary, fontSize: 13 }}>空闲连接</span>
              <span style={{ fontWeight: 600 }}>{d.mysql?.idle ?? 0}</span>
            </div>
            <div style={{ display: 'flex', justifyContent: 'space-between', padding: '6px 0' }}>
              <span style={{ color: COLORS.textSecondary, fontSize: 13 }}>最大连接数</span>
              <span style={{ fontWeight: 600 }}>{d.mysql?.max_open ?? 0}</span>
            </div>
          </Card>

          {/* Nginx */}
          <Card style={cardStyle} title={<span style={{ display: 'flex', alignItems: 'center', gap: 6 }}><HddOutlined /> Nginx</span>}
            styles={{ header: { borderBottom: `1px solid ${COLORS.borderLight}` } }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', padding: '6px 0' }}>
              <span style={{ color: COLORS.textSecondary, fontSize: 13 }}>Worker 进程数</span>
              <span style={{ fontWeight: 600 }}>{d.nginx?.workers ?? 0}</span>
            </div>
            <div style={{ display: 'flex', justifyContent: 'space-between', padding: '6px 0' }}>
              <span style={{ color: COLORS.textSecondary, fontSize: 13 }}>每 Worker FD 数</span>
              <span style={{ fontWeight: 600, color: (d.nginx?.worker_fds ?? 0) > 500 ? COLORS.warning : COLORS.success }}>{(d.nginx?.worker_fds ?? 0) < 0 ? 'N/A' : (d.nginx?.worker_fds ?? 0)}</span>
            </div>
          </Card>
        </Col>
      </Row>
    </div>
  );
}
