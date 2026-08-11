import { useState, useEffect } from 'react';
import { useParams, useNavigate } from 'react-router-dom';
import { Card, Row, Col, Statistic, Table, Tag, Typography, Button, DatePicker, Select, Descriptions, Switch, InputNumber, Progress, App as AntdApp } from 'antd';
import { ArrowLeftOutlined } from '@ant-design/icons';
import ReactECharts from 'echarts-for-react';
import type { EChartsOption } from 'echarts';
import dayjs from 'dayjs';
import { useApi, useApiPolling, put } from '../api/hooks';
import { COLORS, cardStyle, pageTitleStyle } from '../theme';
import { baseOption, defaultTooltip, defaultLegend, defaultGrid, yAxisLeft, yAxisRight, xAxisCategory, lineSeries } from '../utils/chart';

interface PlanInfo { id: number; name: string; rta_path: string; timeout_ms: number; enabled: boolean; channel_name?: string; customer_name?: string; product_name?: string; }
interface ConvStat { name: string; count: number; rate: number; }
interface PlanSummary { rta_requests: number; bid_yes: number; clicks: number; click_ok: number; supplement_pv: number; conversions: Record<string, ConvStat>; total_cost: number; }
interface ExpCfg { enabled: boolean; target_ctr: number; max_supplement_per_req: number; min_clicks_before_start: number; }
interface DetailResp { plan: PlanInfo; summary: PlanSummary; exposure_config?: ExpCfg; }
interface HourlyPt { hour: string; rta_requests: number; bid_yes: number; clicks: number; supplement_pv: number; activations: number; payments: number; registrations: number; cost: number; }
interface ConvRow { key: string; name: string; count: number; rate: number; }
interface ConvRec { id: number; click_id: string; action_type: number; action_name: string; cost_price: number; qtt_status: number; created_at: string; click_time: string; }
interface PageRes<T> { list: T[]; total: number; page: number; page_size: number; }

const CONV_TYPES = [{ key: '1', name: '激活' }, { key: '2', name: '下单' }, { key: '3', name: '注册' }, { key: '4', name: '付费' }, { key: '7', name: '次留' }, { key: '9', name: '三留' }, { key: '10', name: '七留' }, { key: '21', name: '表单' }];

export default function PlanDetail() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const planId = id ?? '';
  const { message } = AntdApp.useApp();
  const [hourlyDate, setHourlyDate] = useState(dayjs.tz().format('YYYY-MM-DD'));
  const [convPage, setConvPage] = useState(1);
  const [convPageSize, setConvPageSize] = useState(20);
  const [actionType, setActionType] = useState<number | undefined>();
  const [expEnabled, setExpEnabled] = useState(true);
  const [expTargetCTR, setExpTargetCTR] = useState(20.0);
  const [expMaxSupp, setExpMaxSupp] = useState(5);
  const [expMinClicks, setExpMinClicks] = useState(10);
  const [expSaving, setExpSaving] = useState(false);

  const { data: detailData, isLoading: detailLoading } = useApiPolling<DetailResp>(['plan-detail', planId], planId ? `/plans/${planId}/detail` : null, 30000);
  const { data: hourlyData = [], isLoading: hourlyLoading } = useApiPolling<HourlyPt[]>(['plan-hourly', planId, hourlyDate], planId ? `/plans/${planId}/hourly?date=${hourlyDate}` : null, 30000);
  const convUrl = planId ? `/plans/${planId}/conversions?page=${convPage}&page_size=${convPageSize}${actionType !== undefined ? `&action_type=${actionType}` : ''}` : null;
  const { data: convData, isLoading: convLoading } = useApi<PageRes<ConvRec>>(['plan-conv', planId, String(convPage), String(convPageSize), String(actionType ?? 'all')], convUrl);

  const [expLoaded, setExpLoaded] = useState(false);
  useEffect(() => {
    setExpLoaded(false);
  }, [planId]);
  useEffect(() => {
    if (!expLoaded && detailData?.exposure_config) {
      setExpEnabled(detailData.exposure_config.enabled);
      setExpTargetCTR(detailData.exposure_config.target_ctr ?? 20.0);
      setExpMaxSupp(detailData.exposure_config.max_supplement_per_req ?? 5);
      setExpMinClicks(detailData.exposure_config.min_clicks_before_start ?? 10);
      setExpLoaded(true);
    }
  }, [detailData, expLoaded]);

  const plan = detailData?.plan;
  const summary = detailData?.summary ?? {} as PlanSummary;
  const rtaReq = summary.rta_requests ?? 0;
  const bidYes = summary.bid_yes ?? 0;
  const clicks = summary.clicks ?? 0;
  const suppPv = summary.supplement_pv ?? 0;
  const totalCost = summary.total_cost ?? 0;
  const activations = summary.conversions?.['1']?.count ?? 0;
  const payments = summary.conversions?.['4']?.count ?? 0;
  const ctr = rtaReq > 0 ? (clicks / rtaReq) * 100 : 0;

  const convRows: ConvRow[] = CONV_TYPES.map(t => {
    const s = summary.conversions?.[t.key];
    const count = s?.count ?? 0;
    const rate = clicks > 0 ? (count / clicks) * 100 : 0;
    return { key: t.key, name: t.name, count, rate };
  });

  const hourlyMap = new Map<string, HourlyPt>();
  (hourlyData ?? []).forEach(h => hourlyMap.set(h.hour, h));
  const hours24 = Array.from({ length: 24 }, (_, h) => `${String(h).padStart(2, '0')}:00`);
  const hourReq = hours24.map(h => hourlyMap.get(h)?.rta_requests ?? 0);
  const hourClicks = hours24.map(h => hourlyMap.get(h)?.clicks ?? 0);

  const hourlyOption: EChartsOption = {
    ...baseOption, tooltip: defaultTooltip,
    legend: { ...defaultLegend, data: ['请求数', '点击数'] },
    grid: defaultGrid,
    xAxis: xAxisCategory(hours24),
    yAxis: [yAxisLeft('请求数'), yAxisRight('点击数')],
    series: [
      lineSeries('请求数', hourReq, COLORS.primary, 0, true),
      lineSeries('点击数', hourClicks, COLORS.info, 1, false),
    ] as EChartsOption['series'],
  };

  const statCards = [
    { t: 'RTA请求', v: rtaReq, c: COLORS.primary },
    { t: '竞价成功', v: bidYes, c: COLORS.success },
    { t: '点击数', v: clicks, c: COLORS.info },
    { t: '补量PV', v: suppPv, c: COLORS.cyan },
    { t: '激活数', v: activations, c: COLORS.purple },
    { t: '付费数', v: payments, c: COLORS.warning },
    { t: '总花费', v: totalCost, c: COLORS.danger, prefix: '¥', precision: 2 },
    { t: 'CTR', v: ctr, c: COLORS.cyan, suffix: '%', precision: 2 },
  ];
  return (
    <div>
      <Card style={{ ...cardStyle, marginBottom: 12 }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 12 }}>
          <Typography.Title level={4} style={{ ...pageTitleStyle, margin: 0 }}>投放计划详情</Typography.Title>
          <Button icon={<ArrowLeftOutlined />} onClick={() => navigate(-1)}>返回</Button>
        </div>
        <Descriptions column={4} size="small">
          <Descriptions.Item label="计划名称">{plan?.name ?? '-'}</Descriptions.Item>
          <Descriptions.Item label="RTA路径"><Typography.Text copyable style={{ color: COLORS.primary }}>{plan?.rta_path ?? '-'}</Typography.Text></Descriptions.Item>
          <Descriptions.Item label="超时">{plan?.timeout_ms ? `${plan.timeout_ms}ms` : '-'}</Descriptions.Item>
          <Descriptions.Item label="状态">{plan && <Tag color={plan.enabled ? 'green' : 'red'}>{plan.enabled ? '运行中' : '已停止'}</Tag>}</Descriptions.Item>
        </Descriptions>
      </Card>
      <Row gutter={[12, 12]} style={{ marginBottom: 12 }}>
        {statCards.map(s => (
          <Col xs={12} sm={8} md={6} lg={3} key={s.t}>
            <Card size="small" style={cardStyle} loading={detailLoading}>
              <Statistic title={s.t} value={s.v} suffix={s.suffix} prefix={s.prefix} precision={s.precision}
                valueStyle={{ color: s.c, fontSize: 24, fontWeight: 600 }} groupSeparator="," />
            </Card>
          </Col>
        ))}
      </Row>
      <Card style={{ ...cardStyle, marginBottom: 12 }} title="转化详情" styles={{ body: { padding: 0 } }}>
        <Table<ConvRow> dataSource={convRows} rowKey="key" size="small" pagination={false} loading={detailLoading}
          columns={[
            { title: '转化类型', dataIndex: 'name', key: 'name' },
            { title: '数量', dataIndex: 'count', key: 'count', render: (v: number) => v.toLocaleString() },
            { title: '转化率', dataIndex: 'rate', key: 'rate', render: (v: number) => <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}><Progress percent={Math.min(v, 100)} size="small" style={{ width: 100 }} /><span>{v.toFixed(2)}%</span></div> },
          ]} />
      </Card>
      <Card style={{ ...cardStyle, marginBottom: 12 }} title="分时段趋势" extra={<DatePicker value={dayjs(hourlyDate)} onChange={d => d && setHourlyDate(d.format('YYYY-MM-DD'))} allowClear={false} disabledDate={(c) => c && c.isAfter(dayjs())} />}>
        <ReactECharts option={hourlyOption} style={{ height: 320 }} notMerge />
      </Card>
      <Card style={{ ...cardStyle, marginBottom: 12 }} title="转化明细" extra={<Select placeholder="筛选类型" allowClear style={{ width: 150 }} value={actionType} onChange={v => { setActionType(v); setConvPage(1); }} options={CONV_TYPES.map(t => ({ value: Number(t.key), label: t.name }))} />} styles={{ body: { padding: 0 } }}>
        <Table<ConvRec> columns={[
          { title: '时间', dataIndex: 'created_at', key: 'created_at', width: 170, render: (v: string) => v ? dayjs.tz(v).format('MM-DD HH:mm:ss') : '-' },
          { title: 'click_id', dataIndex: 'click_id', key: 'click_id', width: 220, ellipsis: true },
          { title: '类型', dataIndex: 'action_name', key: 'action_name', width: 100, render: (v: string, r: ConvRec) => v || CONV_TYPES.find(t => Number(t.key) === r.action_type)?.name || String(r.action_type) },
          { title: '金额', dataIndex: 'cost_price', key: 'cost_price', width: 100, render: (v: number) => v ? `¥${v.toFixed(2)}` : '-' },
          { title: '回传状态', dataIndex: 'qtt_status', key: 'qtt_status', width: 100, render: (v: number) => <Tag color={v === 200 ? 'green' : 'red'}>{v === 200 ? '成功' : `失败(${v})`}</Tag> },
        ]} dataSource={convData?.list ?? []} rowKey="id" size="small" loading={convLoading} scroll={{ x: 700 }}
          pagination={{ current: convPage, pageSize: convPageSize, total: convData?.total ?? 0, showSizeChanger: true, showTotal: t => `共 ${t} 条`, onChange: (p, ps) => { setConvPage(p); setConvPageSize(ps); } }} />
      </Card>
      <Card style={cardStyle} title="曝光补量配置" size="small">
        <Row gutter={[24, 16]} align="middle">
          <Col span={4}><div style={{ marginBottom: 4, color: COLORS.textSecondary }}>启用</div><Switch checked={expEnabled} onChange={setExpEnabled} /></Col>
          <Col span={5}><div style={{ marginBottom: 4, color: COLORS.textSecondary }}>目标CTR(%)</div><InputNumber min={1} max={100} step={0.1} value={expTargetCTR} onChange={v => setExpTargetCTR(v ?? 20)} style={{ width: '100%' }} /></Col>
          <Col span={5}><div style={{ marginBottom: 4, color: COLORS.textSecondary }}>单次最大补发PV</div><InputNumber min={1} max={20} value={expMaxSupp} onChange={v => setExpMaxSupp(v ?? 5)} style={{ width: '100%' }} /></Col>
          <Col span={5}><div style={{ marginBottom: 4, color: COLORS.textSecondary }}>冷启动点击数</div><InputNumber min={0} max={1000} value={expMinClicks} onChange={v => setExpMinClicks(v ?? 10)} style={{ width: '100%' }} /></Col>
          <Col span={5}><Button type="primary" loading={expSaving} onClick={async () => { setExpSaving(true); try { await put(`/plans/${planId}/exposure`, { enabled: expEnabled, target_ctr: expTargetCTR, max_supplement_per_req: expMaxSupp, min_clicks_before_start: expMinClicks }); message.success('曝光配置已保存'); } catch { message.error('保存失败'); } setExpSaving(false); }}>保存</Button></Col>
        </Row>
        <div style={{ marginTop: 12, color: COLORS.textTertiary, fontSize: 12 }}>配置保存后约 60 秒自动生效（配置热加载）</div>
      </Card>
    </div>
  );
}
