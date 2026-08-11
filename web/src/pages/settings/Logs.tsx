import { useState } from 'react';
import { Table, Card, Typography, Empty } from 'antd';
import dayjs from 'dayjs';
import { useApi } from '../../api/hooks';
import type { OperationLog, PageResult } from '../../api/types';
import { cardStyle, pageTitleStyle } from '../../theme';

export default function SettingsLogs() {
  const [page, setPage] = useState(1);
  const { data, isLoading } = useApi<PageResult<OperationLog>>(['sys-logs', String(page)], `/system/logs?page=${page}&page_size=20`);

  return (
    <div>
      <Typography.Title level={4} style={pageTitleStyle}>操作日志</Typography.Title>
      <Card style={cardStyle} styles={{ body: { padding: 0 } }}>
        <Table<OperationLog>
          dataSource={data?.list || []} rowKey="id" size="small" loading={isLoading}
          locale={{ emptyText: <Empty description="暂无日志" /> }}
          pagination={{ current: page, total: data?.total || 0, pageSize: 20, showTotal: t => `共 ${t} 条`, onChange: setPage }}
          columns={[
            { title: '时间', dataIndex: 'created_at', key: 'created_at', width: 180, render: (v: string) => v ? dayjs.tz(v).format('YYYY-MM-DD HH:mm:ss') : '-' },
            { title: '用户ID', dataIndex: 'user_id', key: 'user_id', width: 80 },
            { title: '操作', dataIndex: 'action', key: 'action', width: 120 },
            { title: '对象', dataIndex: 'target', key: 'target', width: 200 },
            { title: '详情', dataIndex: 'detail', key: 'detail', ellipsis: true },
          ]} />
      </Card>
    </div>
  );
}
