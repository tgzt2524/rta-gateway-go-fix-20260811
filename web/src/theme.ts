// ============================================================
// 设计系统令牌 — 浅色主题 (Ant Design Pro 风格)
// ============================================================

export const COLORS = {
  // 背景
  bgPage: '#f5f5f5',
  bgCard: '#ffffff',
  bgCardHover: '#fafafa',
  bgInput: '#ffffff',
  bgElevated: '#ffffff',

  // 边框
  border: '#d9d9d9',
  borderLight: '#f0f0f0',

  // 文字
  textPrimary: 'rgba(0,0,0,0.88)',
  textSecondary: 'rgba(0,0,0,0.65)',
  textTertiary: 'rgba(0,0,0,0.45)',
  textQuaternary: 'rgba(0,0,0,0.25)',

  // 品牌色
  primary: '#1668dc',
  primaryHover: '#4096ff',

  // 数据色
  success: '#52c41a',
  warning: '#faad14',
  danger: '#ff4d4f',
  info: '#08979c',
  purple: '#722ed1',
  cyan: '#13c2c2',
} as const;

export const cardStyle = {
  background: COLORS.bgCard,
  border: `1px solid ${COLORS.borderLight}`,
  borderRadius: 8,
} as const;

export const pageTitleStyle = {
  color: COLORS.textPrimary,
  marginBottom: 16,
  fontWeight: 600,
} as const;
