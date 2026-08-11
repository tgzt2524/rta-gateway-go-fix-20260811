import { useState } from 'react';
import { Card, Radio, DatePicker, Table, Typography } from 'antd';
import ReactECharts from 'echarts-for-react';
import type { EChartsOption } from 'echarts';
import dayjs from 'dayjs';
import { useApi } from '../../api/hooks';
import type { CompareData } from '../../api/types';
import { COLORS, cardStyle, pageTitleStyle } from '../../theme';
import { baseOption, defaultTooltip, defaultLegend, defaultGrid, yAxisLeft, xAxisCategory, barSeries } from '../../utils/chart';

export default function StatsCompare() {
  const [dim, setDim] = useState<'product' | 'channel' | 'customer' | 'plan'>('product');
  const [date, setDate] = useState(dayjs.tz().format('YYYY-MM-DD'));
  const url = `/stats/compare?dim=${dim}&date=${date}`;
  const { data, isLoading } = useApi<CompareData>(['stats-compare', url], url);
  const items = data?.data ?? [];

  const option: EChartsOption = {
    ...baseOption, tooltip: defaultTooltip,
    legend: { ...defaultLegend, data: ['点击', '点击成功'] },
    grid: defaultGrid,
    xAxis: xAxisCategory(items.map(i => i.dim_name), items.length > 6 ? 30 : 0),
    yAxis: [yAxisLeft('数量')],
    series: [
      barSeries('点击', items.map(i => i.clicks), COLORS.primary),
      barSeries('点击成功', items.map(i => i.click_ok), COLORS.success),
    ] as EChartsOption['series'],
  };

  return (
    <div>
      <Typography.Title level={4} style={pageTitleStyle}>路由对比</Typography.Title>
      <div style={{ marginBottom: 12, display: 'flex', gap: 12, alignItems: 'center' }}>
        <Radio.Group value={dim} onChange={e => setDim(e.target.value)}>
          <Radio.Button value="product">按产品</Radio.Button>
          <Radio.Button value="channel">按媒体</Radio.Button>
          <Radio.Button value="customer">按广告主</Radio.Button>
          <Radio.Button value="plan">按计划</Radio.Button>
        </Radio.Group>
        <DatePicker value={dayjs(date)} onChange={d => d && setDate(d.format('YYYY-MM-DD'))} allowClear={false} disabledDate={(c) => c && c.isAfter(dayjs())} />
      </div>
      <Card style={{ ...cardStyle, marginBottom: 12 }} loading={isLoading}>
        {items.length > 0 ? (
          <ReactECharts option={option} style={{ height: 320 }} notMerge />
        ) : (
          <div style={{ height: 320, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
            <Typography.Text style={{ color: COLORS.textTertiary }}>暂无数据</Typography.Text>
          </div>
        )}
      </Card>
      <Card style={cardStyle} title="对比明细" styles={{ body: { padding: 0 } }}>
        <Table dataSource={items} rowKey="dim_name" size="small" pagination={false} loading={isLoading} locale={{ emptyText: '暂无数据' }}
          columns={[
            { title: '名称', dataIndex: 'dim_name', key: 'dim_name' },
            { title: '点击', dataIndex: 'clicks', key: 'clicks', sorter: (a: any, b: any) => a.clicks - b.clicks, render: (v: number) => v.toLocaleString() },
            { title: '点击成功', dataIndex: 'click_ok', key: 'click_ok', sorter: (a: any, b: any) => a.click_ok - b.click_ok, render: (v: number) => v.toLocaleString() },
          ]} />
      </Card>
    </div>
  );
}
