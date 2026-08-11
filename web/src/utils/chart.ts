import type { EChartsOption, YAXisComponentOption, SeriesOption } from 'echarts';
import { COLORS } from '../theme';

// ============================================================
// ECharts 浅色统一配置
// ============================================================

export const axisLabelColor = COLORS.textTertiary;
export const splitLineColor = '#f0f0f0';
export const axisLineColor = '#d9d9d9';
export const legendTextColor = COLORS.textSecondary;

export const defaultGrid = { left: 55, right: 55, bottom: 30, top: 45, containLabel: false };

export const defaultTooltip: EChartsOption['tooltip'] = {
  trigger: 'axis',
  backgroundColor: '#fff',
  borderColor: COLORS.border,
  textStyle: { color: COLORS.textPrimary, fontSize: 12 },
  axisPointer: { type: 'line', lineStyle: { color: COLORS.primary, width: 1, type: 'dashed' } },
  valueFormatter: (v: number | string) => typeof v === 'number' ? v.toLocaleString('en-US') : v,
};

export const defaultLegend = {
  textStyle: { color: legendTextColor, fontSize: 12 },
  top: 4, itemWidth: 12, itemHeight: 12,
};

export const yAxisLeft = (name?: string): YAXisComponentOption => ({
  type: 'value', name,
  nameTextStyle: { color: axisLabelColor, fontSize: 11 },
  axisLabel: { color: axisLabelColor, fontSize: 11 },
  splitLine: { lineStyle: { color: splitLineColor } },
});

export const yAxisRight = (name?: string): YAXisComponentOption => ({
  type: 'value', name,
  nameTextStyle: { color: axisLabelColor, fontSize: 11 },
  axisLabel: { color: axisLabelColor, fontSize: 11 },
  splitLine: { show: false },
});

export const xAxisCategory = (data: string[], rotate = 0) => ({
  type: 'category' as const, data,
  axisLabel: { color: axisLabelColor, fontSize: 11, rotate },
  axisLine: { lineStyle: { color: axisLineColor } },
  axisTick: { show: false },
});

export function areaGradient(color: string) {
  return {
    type: 'linear' as 'linear',
    x: 0, y: 0, x2: 0, y2: 1,
    colorStops: [
      { offset: 0, color: color + '33' },
      { offset: 1, color: color + '05' },
    ],
  };
}

export function lineSeries(name: string, data: number[], color: string, yAxisIndex = 0, area = false): SeriesOption {
  const s: Record<string, unknown> = {
    name, type: 'line', smooth: true, data, yAxisIndex,
    symbol: 'circle', symbolSize: 4, showSymbol: false,
    itemStyle: { color }, lineStyle: { width: 2, color },
  };
  if (area) s.areaStyle = areaGradient(color);
  return s as unknown as SeriesOption;
}

export function barSeries(name: string, data: number[], color: string): SeriesOption {
  return { name, type: 'bar', data, itemStyle: { color, borderRadius: [3, 3, 0, 0] }, barMaxWidth: 32 } as unknown as SeriesOption;
}

export const baseOption: Partial<EChartsOption> = { backgroundColor: 'transparent' };
