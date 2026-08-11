import { useState, useMemo } from 'react';
import { Table, Card, Select, Input, Button, Drawer, Descriptions, Tag, Typography, Space, Empty, Alert } from 'antd';
import { ReloadOutlined, EyeOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import { useApi } from '../api/hooks';
import DateRangePicker from '../components/DateRangePicker';
import type { ClickRecord, PageResult, Customer } from '../api/types';
import { COLORS, cardStyle, pageTitleStyle } from '../theme';

export default function Clicks() {
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [planId, setPlanId] = useState<number | undefined>();
  const [dateRange, setDateRange] = useState<[dayjs.Dayjs, dayjs.Dayjs] | null>(null);
  const [clickIdSearch, setClickIdSearch] = useState('');
  const [activeClickId, setActiveClickId] = useState<string | null>(null);

  const { data: plansTree = [] } = useApi<Customer[]>(['plans-clicks'], '/plans');

  // 扁平化投放计划用于筛选下拉和名称查找
  const flatPlans = useMemo(() => {
    return (plansTree || []).flatMap(c =>
      (c.products || []).flatMap(p =>
        (p.plans || []).map(pl => ({ id: pl.id, name: pl.name, customer: c.name, product: p.name }))
      )
    );
  }, [plansTree]);

  const planName = (id: number) => flatPlans.find(p => p.id === id)?.name || `#${id}`;

  const params = new URLSearchParams();
  if (planId) params.append('plan_id', String(planId));
  if (dateRange) { params.append('start', dateRange[0].format('YYYY-MM-DD HH:mm:ss')); params.append('end', dateRange[1].format('YYYY-MM-DD HH:mm:ss')); }
  if (clickIdSearch) params.append('click_id', clickIdSearch);
  params.append('page', String(page)); params.append('page_size', String(pageSize));
  const listUrl = `/clicks?${params.toString()}`;
  const { data: pageData, isLoading, isError } = useApi<PageResult<ClickRecord>>(['clicks', listUrl], listUrl);
  const { data: detail, isLoading: detailLoading } = useApi<ClickRecord>(['click-detail', activeClickId], activeClickId ? `/clicks/${activeClickId}` : null);

  const handleReset = () => { setPlanId(undefined); setDateRange(null); setClickIdSearch(''); setPage(1); };

  const columns = [
    { title: '时间', dataIndex: 'created_at', key: 'created_at', width: 170, render: (v: string) => dayjs.tz(v).format('MM-DD HH:mm:ss') },
    { title: '投放计划', dataIndex: 'plan_id', key: 'plan_id', width: 140, render: (v: number) => planName(v) },
    { title: 'click_id', dataIndex: 'click_id', key: 'click_id', width: 200, ellipsis: true, render: (v: string) => <a onClick={() => setActiveClickId(v)}>{v}</a> },
    { title: '设备ID', dataIndex: 'device_id', key: 'device_id', width: 200, ellipsis: true },
    { title: 'req_id', dataIndex: 'req_id', key: 'req_id', width: 160, ellipsis: true, render: (v: string) => v || <span style={{ color: COLORS.textTertiary }}>-</span> },
    { title: '客户响应', dataIndex: 'weibo_status', key: 'weibo_status', width: 100, render: (v: number) => <Tag color={v === 200 ? 'green' : 'red'}>{v}</Tag> },
    { title: '耗时(ms)', dataIndex: 'weibo_ms', key: 'weibo_ms', width: 90, sorter: (a: ClickRecord, b: ClickRecord) => a.weibo_ms - b.weibo_ms, render: (v: number) => v?.toLocaleString() },
    { title: '匹配', dataIndex: 'matched', key: 'matched', width: 70, render: (v: boolean) => v ? <Tag color="green">是</Tag> : <Tag>否</Tag> },
    { title: '操作', key: 'action', width: 70, render: (_: unknown, r: ClickRecord) => <Button type="link" size="small" icon={<EyeOutlined />} onClick={() => setActiveClickId(r.click_id)}>详情</Button> },
  ];

  return (
    <div>
      <Typography.Title level={4} style={pageTitleStyle}>点击记录</Typography.Title>
      <Card style={{ ...cardStyle, marginBottom: 12 }}>
        <Space wrap>
          <Select placeholder="选择投放计划" allowClear style={{ width: 200 }} value={planId} onChange={v => { setPlanId(v); setPage(1); }} options={flatPlans.map(p => ({ value: p.id, label: p.name }))} />
          <DateRangePicker onChange={dates => { setDateRange(dates); setPage(1); }} />
          <Input.Search placeholder="搜索 click_id" allowClear style={{ width: 220 }} onSearch={v => { setClickIdSearch(v); setPage(1); }} />
          <Button icon={<ReloadOutlined />} onClick={handleReset}>重置</Button>
        </Space>
      </Card>
      {isError && <Alert type="error" message="数据加载失败，请检查网络后重试" style={{ marginBottom: 12 }} showIcon />}
      <Card style={cardStyle} styles={{ body: { padding: 0 } }}>
        <Table<ClickRecord> columns={columns} dataSource={pageData?.list ?? []} rowKey="click_id" loading={isLoading} size="small" scroll={{ x: 1130 }}
          locale={{ emptyText: <Empty description="暂无点击记录" /> }}
          pagination={{ current: page, pageSize, total: pageData?.total ?? 0, showSizeChanger: true, showTotal: t => `共 ${t} 条`, onChange: (p, ps) => { setPage(p); setPageSize(ps); } }} />
      </Card>
      <Drawer title="点击详情" open={!!activeClickId} onClose={() => setActiveClickId(null)} width={640} loading={detailLoading}>
        {detail && (
          <Descriptions column={2} bordered size="small">
            <Descriptions.Item label="click_id" span={2}>{detail.click_id}</Descriptions.Item>
            <Descriptions.Item label="投放计划">{planName(detail.plan_id)}</Descriptions.Item>
            <Descriptions.Item label="匹配状态">{detail.matched ? <Tag color="green">已匹配</Tag> : <Tag color="red">未匹配</Tag>}</Descriptions.Item>
            <Descriptions.Item label="设备ID" span={2}>{detail.device_id || '-'}</Descriptions.Item>
            <Descriptions.Item label="req_id" span={2}>{detail.req_id || '-'}</Descriptions.Item>
            <Descriptions.Item label="客户响应"><Tag color={detail.weibo_status === 200 ? 'green' : 'red'}>{detail.weibo_status}</Tag></Descriptions.Item>
            <Descriptions.Item label="耗时">{detail.weibo_ms?.toLocaleString()} ms</Descriptions.Item>
            <Descriptions.Item label="客户端IP">{detail.client_ip || '-'}</Descriptions.Item>
            <Descriptions.Item label="时间">{dayjs.tz(detail.created_at).format('YYYY-MM-DD HH:mm:ss')}</Descriptions.Item>
            <Descriptions.Item label="回调URL" span={2}><Typography.Text copyable style={{ wordBreak: 'break-all', fontSize: 12 }}>{detail.callback_url}</Typography.Text></Descriptions.Item>
          </Descriptions>
        )}
      </Drawer>
    </div>
  );
}
