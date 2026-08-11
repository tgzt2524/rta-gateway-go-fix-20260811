/** 整数：千分位，如 70508 → "70,508" */
export const fmtNum = (n: number | undefined | null): string =>
  (n ?? 0).toLocaleString('en-US');

/** 百分比：默认1位小数，如 33.33333 → "33.3%" */
export const fmtPct = (n: number | undefined | null, decimals = 1): string =>
  `${(n ?? 0).toFixed(decimals)}%`;

/** 毫秒：取整，如 42.7 → "43ms" */
export const fmtMs = (n: number | undefined | null): string =>
  `${Math.round(n ?? 0)}ms`;

/** 金额：2位小数，如 15.5 → "¥15.50" */
export const fmtYuan = (n: number | undefined | null): string =>
  `¥${(n ?? 0).toFixed(2)}`;
