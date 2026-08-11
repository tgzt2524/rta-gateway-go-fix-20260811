import { useState } from 'react';
import { Card, Progress, Table, Tag, Button, Row, Col, Typography, App, Popconfirm, Empty } from 'antd';
import { useApi, post } from '../../api/hooks';
import type { DiskStatus } from '../../api/types';
import { COLORS, cardStyle, pageTitleStyle } from '../../theme';

export default function SettingsDisk() {
  const { message } = App.useApp();
  const { data, refetch, isLoading } = useApi<DiskStatus>(['sys-disk'], '/system/disk');
  const [cleaning, setCleaning] = useState(false);
  const d = data;
  const statusColor: Record<string, string> = { normal: COLORS.success, warning: COLORS.warning, critical: COLORS.danger, emergency: COLORS.danger };

  const onCleanup = async () => {
    setCleaning(true);
    try { await post('/system/disk/cleanup', {}); message.success('清理完成'); refetch(); }
    catch { message.error('清理失败'); }
    setCleaning(false);
  };

  return (
    <div>
      <Typography.Title level={4} style={pageTitleStyle}>磁盘监控</Typography.Title>
      <Card style={{ ...cardStyle, marginBottom: 16 }} loading={isLoading}>
        <Row align="middle" gutter={16}>
          <Col span={16}><Progress percent={Math.round(d?.usage_percent || 0)} strokeColor={statusColor[d?.status || 'normal']} /></Col>
          <Col span={4}><Tag color={d?.status === 'normal' ? 'green' : d?.status === 'warning' ? 'orange' : 'red'}>{d?.status || 'unknown'}</Tag></Col>
          <Col span={4}><Popconfirm title="确认执行手动清理？清理后不可恢复。" onConfirm={onCleanup}><Button danger loading={cleaning}>手动清理</Button></Popconfirm></Col>
        </Row>
      </Card>
      <Card style={cardStyle} title="数据表占用" styles={{ body: { padding: 0 } }}>
        <Table dataSource={d?.tables || []} rowKey="table" pagination={false} size="small" loading={isLoading}
          columns={[
            { title: '表名', dataIndex: 'table', key: 'table' },
            { title: '行数', dataIndex: 'rows', key: 'rows', render: (v: number) => v?.toLocaleString() },
            { title: '大小(MB)', dataIndex: 'size_mb', key: 'size_mb', render: (v: number) => v?.toFixed(1) },
          ]} />
      </Card>
    </div>
  );
}
