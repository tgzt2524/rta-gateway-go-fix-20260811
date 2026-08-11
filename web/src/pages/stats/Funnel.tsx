import { useState } from 'react';
import { Card, Row, Col, DatePicker, Table, Typography, Statistic } from 'antd';
import ReactECharts from 'echarts-for-react';
import type { EChartsOption } from 'echarts';
import dayjs from 'dayjs';
import { useApi } from '../../api/hooks';
import type { FunnelData } from '../../api/types';
import { COLORS, cardStyle, pageTitleStyle } from '../../theme';
import { baseOption, defaultTooltip } from '../../utils/chart';

const ACTION_NAMES: Record<string, string> = {
  '1': '激活', '2': '下单', '3': '注册', '4': '付费', '7': '次留', '9': '三留', '10': '七留', '21': '表单',
};

export default function StatsFunnel() {
  const [date, setDate] = useState(dayjs.tz().format('YYYY-MM-DD'));
  const url = `/stats/funnel?date=${date}`;
  const { data, isLoading } = useApi<FunnelData>(['stats-funnel', url], url);
  const d = data ?? {} as FunnelData;
  const byType = d.callback_by_type ?? {};

  const funnelData = [
    { name: 'RTA请求', value: d.rta_total ?? 0 },
    { name: '竞价成功', value: d.bid_yes ?? 0 },
    { name: '点击', value: d.clicks ?? 0 },
    { name: '回调', value: d.callbacks ?? 0 },
  ].filter(s => s.value > 0);

  const option: EChartsOption = {
    ...baseOption,
    tooltip: { ...defaultTooltip, trigger: 'item', formatter: '{b}: {c}' },
    series: [{
      type: 'funnel', left: '10%', right: '10%', top: 40, bottom: 20,
      label: { color: COLORS.textPrimary, fontSize: 13 },
      itemStyle: { borderColor: COLORS.bgCard, borderWidth: 1 },
      data: funnelData,
      sort: 'descending',
      color: [COLORS.primary, COLORS.success, COLORS.info, COLORS.purple],
    }],
  };

  const typeRows = Object.entries(byType).map(([k, v]) => ({
    key: k, name: ACTION_NAMES[k] || k, count: v,
  }));

  return (
    <div>
      <Typography.Title level={4} style={pageTitleStyle}>转化漏斗</Typography.Title>
      <div style={{ marginBottom: 12 }}>
        <DatePicker value={dayjs(date)} onChange={(d) => d && setDate(d.format('YYYY-MM-DD'))} allowClear={false} disabledDate={(c) => c && c.isAfter(dayjs())} />
      </div>
      <Row gutter={[12, 12]} style={{ marginBottom: 12 }}>
        {[
          { t: 'RTA请求', v: d.rta_total ?? 0, c: COLORS.primary },
          { t: '竞价成功', v: d.bid_yes ?? 0, c: COLORS.success },
          { t: '点击', v: d.clicks ?? 0, c: COLORS.info },
          { t: '回调', v: d.callbacks ?? 0, c: COLORS.purple },
        ].map(s => (
          <Col xs={12} sm={6} key={s.t}>
            <Card size="small" style={cardStyle} loading={isLoading}>
              <Statistic title={s.t} value={s.v} valueStyle={{ color: s.c, fontSize: 24, fontWeight: 600 }} groupSeparator="," />
            </Card>
          </Col>
        ))}
      </Row>
      <Card style={{ ...cardStyle, marginBottom: 12 }} loading={isLoading}>
        {funnelData.length > 0 ? (
          <ReactECharts option={option} style={{ height: 300 }} notMerge />
        ) : (
          <div style={{ height: 300, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
            <Typography.Text style={{ color: COLORS.textTertiary }}>暂无数据</Typography.Text>
          </div>
        )}
      </Card>
      <Card style={cardStyle} title="回调类型明细" styles={{ body: { padding: 0 } }}>
        <Table dataSource={typeRows} columns={[
          { title: '转化类型', dataIndex: 'name', key: 'name' },
          { title: '数量', dataIndex: 'count', key: 'count', sorter: (a: any, b: any) => a.count - b.count, render: (v: number) => v.toLocaleString() },
        ]} rowKey="key" size="small" pagination={false} locale={{ emptyText: '暂无转化数据' }} />
      </Card>
    </div>
  );
}
