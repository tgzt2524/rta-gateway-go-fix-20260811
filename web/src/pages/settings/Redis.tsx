import { Row, Col, Card, Statistic, Typography, Progress } from 'antd';
import { useApi } from '../../api/hooks';
import { COLORS, cardStyle, pageTitleStyle } from '../../theme';

export default function SettingsRedis() {
  const { data, isLoading } = useApi<Record<string, string>>(['sys-redis'], '/system/redis');
  const d = data ?? {};
  const usedMem = d.used_memory || '0';
  const maxMem = d.maxmemory || '0';
  const usedPct = maxMem !== '0' ? Math.min((parseInt(usedMem) / parseInt(maxMem)) * 100, 100) : 0;

  return (
    <div>
      <Typography.Title level={4} style={pageTitleStyle}>Redis状态</Typography.Title>
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={12} sm={6}><Card style={cardStyle} loading={isLoading}><Statistic title="已用内存" value={d.used_memory_human || '-'} valueStyle={{ color: COLORS.primary }} /></Card></Col>
        <Col xs={12} sm={6}><Card style={cardStyle} loading={isLoading}><Statistic title="峰值内存" value={d.used_memory_peak_human || '-'} valueStyle={{ color: COLORS.warning }} /></Card></Col>
        <Col xs={12} sm={6}><Card style={cardStyle} loading={isLoading}><Statistic title="连接数" value={d.connected_clients || '-'} valueStyle={{ color: COLORS.info }} /></Card></Col>
        <Col xs={12} sm={6}><Card style={cardStyle} loading={isLoading}><Statistic title="淘汰key数" value={d.evicted_keys || '-'} valueStyle={{ color: COLORS.danger }} /></Card></Col>
      </Row>
      <Card style={cardStyle} title="内存使用率" loading={isLoading}>
        <Progress percent={Math.round(usedPct)} strokeColor={usedPct > 80 ? COLORS.danger : usedPct > 60 ? COLORS.warning : COLORS.success} />
        <div style={{ marginTop: 8, color: COLORS.textTertiary, fontSize: 12 }}>
          {d.used_memory_human || '-'} / {maxMem !== '0' ? (d.maxmemory_human || '-') : '未限制'}
        </div>
      </Card>
    </div>
  );
}
