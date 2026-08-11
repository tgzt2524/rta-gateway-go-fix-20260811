import { useState } from 'react';
import { Card, Radio, Table, Typography, Empty } from 'antd';
import ReactECharts from 'echarts-for-react';
import type { EChartsOption } from 'echarts';
import { useApi } from '../../api/hooks';
import type { TrendDay } from '../../api/types';
import { COLORS, cardStyle, pageTitleStyle } from '../../theme';
import { baseOption, defaultTooltip, defaultLegend, defaultGrid, yAxisLeft, yAxisRight, xAxisCategory, lineSeries } from '../../utils/chart';

export default function StatsTrend() {
  const [days, setDays] = useState(7);
  const url = `/stats/trend?days=${days}`;
  const { data: dayList = [], isLoading } = useApi<TrendDay[]>(['stats-trend', url], url);

  const dates = dayList.map(d => d.date);
  const option: EChartsOption = {
    ...baseOption, tooltip: defaultTooltip,
    legend: { ...defaultLegend, data: ['请求数', 'Bid%', '点击', '回调'] },
    grid: defaultGrid,
    xAxis: xAxisCategory(dates),
    yAxis: [yAxisLeft('请求数'), yAxisRight('%')],
    series: [
      lineSeries('请求数', dayList.map(d => d.rta_requests), COLORS.primary, 0, true),
      lineSeries('Bid%', dayList.map(d => d.rta_requests ? +(d.bid_yes / d.rta_requests * 100).toFixed(1) : 0), COLORS.success, 1, false),
      lineSeries('点击', dayList.map(d => d.clicks), COLORS.info, 0, false),
      lineSeries('回调', dayList.map(d => d.callbacks), COLORS.purple, 0, false),
    ] as EChartsOption['series'],
  };

  return (
    <div>
      <Typography.Title level={4} style={pageTitleStyle}>趋势分析</Typography.Title>
      <div style={{ marginBottom: 12 }}>
        <Radio.Group value={days} onChange={e => setDays(e.target.value)}>
          <Radio.Button value={7}>近7天</Radio.Button>
          <Radio.Button value={14}>近14天</Radio.Button>
          <Radio.Button value={30}>近30天</Radio.Button>
        </Radio.Group>
      </div>
      <Card style={{ ...cardStyle, marginBottom: 12 }} loading={isLoading}>
        {dayList.length > 0 ? (
          <ReactECharts option={option} style={{ height: 320 }} notMerge />
        ) : (
          <div style={{ height: 320, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
            <Typography.Text style={{ color: COLORS.textTertiary }}>暂无数据</Typography.Text>
          </div>
        )}
      </Card>
      <Card style={cardStyle} title="日明细" styles={{ body: { padding: 0 } }}>
        <Table<TrendDay> dataSource={dayList} rowKey="date" size="small" pagination={false} loading={isLoading} scroll={{ x: 700 }}
          locale={{ emptyText: <Empty description="暂无趋势数据" /> }}
          columns={[
            { title: '日期', dataIndex: 'date', key: 'date', width: 110 },
            { title: 'RTA请求', dataIndex: 'rta_requests', key: 'rta_requests', width: 100, sorter: (a: TrendDay, b: TrendDay) => a.rta_requests - b.rta_requests, render: (v: number) => v.toLocaleString() },
            { title: '竞价成功', dataIndex: 'bid_yes', key: 'bid_yes', width: 100, sorter: (a: TrendDay, b: TrendDay) => a.bid_yes - b.bid_yes, render: (v: number) => v.toLocaleString() },
            { title: '点击', dataIndex: 'clicks', key: 'clicks', width: 80, sorter: (a: TrendDay, b: TrendDay) => a.clicks - b.clicks, render: (v: number) => v.toLocaleString() },
            { title: '回调', dataIndex: 'callbacks', key: 'callbacks', width: 80, sorter: (a: TrendDay, b: TrendDay) => a.callbacks - b.callbacks, render: (v: number) => v.toLocaleString() },
            { title: '补量PV', dataIndex: 'supplement_pv', key: 'supplement_pv', width: 90, sorter: (a: TrendDay, b: TrendDay) => a.supplement_pv - b.supplement_pv, render: (v: number) => v.toLocaleString() },
          ]} />
      </Card>
    </div>
  );
}
