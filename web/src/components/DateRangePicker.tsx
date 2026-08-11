import { DatePicker } from 'antd';
import dayjs, { type Dayjs } from 'dayjs';

// ============================================================
// 日期范围选择器组件 — 封装常用预设范围
// ============================================================

const { RangePicker } = DatePicker;

export interface DateRangePickerProps {
  value?: [Dayjs, Dayjs];
  onChange?: (dates: [Dayjs, Dayjs] | null, dateStrings: [string, string] | null) => void;
  style?: React.CSSProperties;
}

// 当前北京时间 (不受浏览器时区影响)
const now = () => dayjs.tz();

export default function DateRangePicker({
  value,
  onChange,
  style,
}: DateRangePickerProps) {
  const presets = [
    { label: '今天', value: [now().startOf('day'), now().endOf('day')] as [Dayjs, Dayjs] },
    { label: '昨天', value: [now().subtract(1, 'day').startOf('day'), now().subtract(1, 'day').endOf('day')] as [Dayjs, Dayjs] },
    { label: '近7天', value: [now().subtract(6, 'day').startOf('day'), now().endOf('day')] as [Dayjs, Dayjs] },
    { label: '近30天', value: [now().subtract(29, 'day').startOf('day'), now().endOf('day')] as [Dayjs, Dayjs] },
  ];

  return (
    <RangePicker
      value={value}
      onChange={(dates, dateStrings) => {
        if (dates && dates[0] && dates[1]) {
          onChange?.(dates as [Dayjs, Dayjs], dateStrings as [string, string]);
        } else {
          onChange?.(null, null);
        }
      }}
      presets={presets}
      style={style ?? { width: 280 }}
      allowClear
    />
  );
}
