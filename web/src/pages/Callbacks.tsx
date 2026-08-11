import { useState, useMemo } from 'react';
import { Table, Card, Select, Button, Tag, Typography, Space, Alert } from 'antd';
import { ReloadOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import { useApi } from '../api/hooks';
import DateRangePicker from '../components/DateRangePicker';
import type { ConversionRecord, PageResult, Customer } from '../api/types';
import { cardStyle, pageTitleStyle } from '../theme';

const ACTION_TYPE_MAP: Record<number, { text: string; color: string }> = {
  0: { text: '激活', color: 'blue' },
  1: { text: '注册', color: 'green' },
  2: { text: '付费', color: 'gold' },
  6: { text: '次留', color: 'purple' },
  26: { text: '表单', color: 'volcano' },
  37: { text: '三留', color: 'magenta' },
  41: { text: '七留', color: 'geekblue' },
};

export default function Callbacks() {
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [planId, setPlanId] = useState<number | undefined>();
  const [op2, setOp2] = useState<number | undefined>();
  const [dateRange, setDateRange] = useState<[dayjs.Dayjs, dayjs.Dayjs] | null>(null);

  const { data: plansTree = [] } = useApi<Customer[]>(['plans-cb'], '/plans');

  const flatPlans = useMemo(() => {
    return (plansTree || []).flatMap(c =>
      (c.products || []).flatMap(p =>
        (p.plans || []).map(pl => ({ id: pl.id, name: pl.name }))
      )
    );
  }, [plansTree]);

  const params = new URLSearchParams();
  params.append('page', String(page));
  params.append('page_size', String(pageSize));
  if (planId) params.append('plan_id', String(planId));
  if (op2 !== undefined) params.append('op2', String(op2));
  if (dateRange) { params.append('start', dateRange[0].format('YYYY-MM-DD HH:mm:ss')); params.append('end', dateRange[1].format('YYYY-MM-DD HH:mm:ss')); }
  const listUrl = `/callbacks?${params.toString()}`;

  const { data: pageData, isLoading, isError } = useApi<PageResult<ConversionRecord>>(['callbacks', listUrl], listUrl);
  const data = pageData ?? { list: [], total: 0, page: 1, page_size: 20 };

  const handleReset = () => { setPlanId(undefined); setOp2(undefined); setDateRange(null); setPage(1); };

  const columns = [
    { title: '时间', dataIndex: 'created_at', key: 'created_at', width: 170, render: (v: string) => dayjs.tz(v).format('MM-DD HH:mm:ss') },
    { title: 'click_id', dataIndex: 'click_id', key: 'click_id', width: 200, ellipsis: true, render: (v: string) => <Typography.Text copyable style={{ fontSize: 12 }}>{v}</Typography.Text> },
    { title: '转化类型', dataIndex: 'op2', key: 'op2', width: 100, render: (v: number) => { const m = ACTION_TYPE_MAP[v]; return m ? <Tag color={m.color}>{m.text}</Tag> : <Tag>{v}</Tag>; } },
    { title: '金额', dataIndex: 'cost_price', key: 'cost_price', width: 100, render: (v: number) => v ? `¥${v.toFixed(2)}` : '-' },
    { title: '回传状态', dataIndex: 'qtt_status', key: 'qtt_status', width: 100, render: (v: number) => <Tag color={v === 200 ? 'green' : 'red'}>{v === 200 ? '成功' : `失败(${v})`}</Tag> },
    { title: '客户/产品', key: 'cp', width: 160, ellipsis: true, render: (_: unknown, r: ConversionRecord) => `${r.customer || '-'}/${r.product || '-'}` },
    { title: '点击时间', dataIndex: 'click_time', key: 'click_time', width: 170, render: (v: string) => v ? dayjs.tz(v).format('MM-DD HH:mm:ss') : '-' },
  ];

  return (
    <div>
      <Typography.Title level={4} style={pageTitleStyle}>转化回调</Typography.Title>
      <Card style={{ ...cardStyle, marginBottom: 12 }}>
        <Space wrap>
          <Select placeholder="选择投放计划" allowClear style={{ width: 200 }} value={planId} onChange={v => { setPlanId(v); setPage(1); }} options={flatPlans.map(p => ({ value: p.id, label: p.name }))} />
          <Select placeholder="转化类型" allowClear style={{ width: 140 }} value={op2} onChange={v => { setOp2(v); setPage(1); }} options={Object.entries(ACTION_TYPE_MAP).map(([k, v]) => ({ value: Number(k), label: v.text }))} />
          <DateRangePicker onChange={dates => { setDateRange(dates); setPage(1); }} />
          <Button icon={<ReloadOutlined />} onClick={handleReset}>重置</Button>
        </Space>
      </Card>
      {isError && <Alert type="error" message="数据加载失败，请检查网络后重试" style={{ marginBottom: 12 }} showIcon />}
      <Card style={cardStyle} styles={{ body: { padding: 0 } }}>
        <Table<ConversionRecord> columns={columns} dataSource={data.list} rowKey="id" loading={isLoading} size="small" scroll={{ x: 1060 }}
          pagination={{ current: page, pageSize, total: data.total, showSizeChanger: true, showTotal: t => `共 ${t} 条`, onChange: (p, ps) => { setPage(p); setPageSize(ps); } }} />
      </Card>
    </div>
  );
}
