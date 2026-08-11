// ============================================================
// TypeScript 类型定义 — 对应后端 API 数据结构
// ============================================================

/** 统一 API 响应包装 */
export interface ApiResponse<T = unknown> {
  code: number;
  data: T;
  msg: string;
}

/** 分页响应 */
export interface PageResult<T> {
  list: T[];
  total: number;
  page: number;
  page_size: number;
}

/** 分页请求参数 */
export interface PageParams {
  page?: number;
  page_size?: number;
}

// ─── 认证 ──────────────────────────────────────

export interface LoginRequest {
  username: string;
  password: string;
}

export interface LoginResponse {
  token: string;
  username: string;
  role: string;
}

// ─── 路由配置 (四级层次) ────────────────────────

/** 媒体 */
export interface Channel {
  id: number;
  name: string;
  display_name: string;
  protocol: 'protobuf' | 'json' | 'get_params';
  method: string;
  click_param_map: Record<string, string>;
  callback_params: string[];
  adapter_name: string;
  enabled: boolean;
  created_at: string;
}

/** 广告主 */
export interface Customer {
  id: number;
  name: string;
  adapter: string;
  url: string;
  created_at: string;
  products?: Product[];
}

/** 产品 */
export interface Product {
  id: number;
  customer_id: number;
  name: string;
  config: Record<string, unknown>;
  enabled: boolean;
  created_at: string;
  plans?: DeliveryPlan[];
}

/** 投放计划 */
export interface DeliveryPlan {
  id: number;
  product_id: number;
  channel_id: number;
  name: string;
  delivery_fid: string;
  rta_path: string;
  method: string;
  timeout_ms: number;
  test_config: Record<string, unknown> | null;
  enabled: boolean;
  created_at: string;
  // 关联字段 (后端 JOIN 返回)
  channel_name?: string;
  customer_name?: string;
  product_name?: string;
}

// ─── 点击追踪 ──────────────────────────────────

export interface ClickRecord {
  click_id: string;
  plan_id: number;
  callback_url: string;
  device_id: string;
  req_id: string;
  matched: boolean;
  weibo_status: number;
  weibo_ms: number;
  client_ip: string;
  created_at: string;
}

// ─── 转化回调 ──────────────────────────────────

export interface ConversionRecord {
  id: number;
  click_id: string;
  callback_url: string;
  plan_id: number;
  customer: string;
  product: string;
  channel: string;
  action_type: number;
  op2: number;
  cost_price: number;
  qtt_status: number;
  qtt_response: string;
  weibo_ip: string;
  click_time: string;
  created_at: string;
}

// ─── 实时统计 ──────────────────────────────────

export interface RealtimeStats {
  qps: number;
  bid_rate: number;
  avg_ms: number;
  timeout_rate: number;
  click_total: number;
  callback_total: number;
  supplement_pv: number;
  ctr?: number;
  routes: RouteStatus[];
  route_click_stats?: RouteClickStat[];
}

export interface RouteClickStat {
  route: string;
  click_total: number;
  click_weibo_ok: number;
  callback_total: number;
  callback_qtt_ok: number;
  supplement_pv: number;
  ctr: number;
  callback_types?: Record<string, number>;
}

export interface RouteStatus {
  name: string;
  qps: number;
  bid_rate: number;
  errors: number;
  timeout_rate: number;
}

// ─── 转化漏斗 ──────────────────────────────────

export interface FunnelData {
  rta_total: number;
  bid_yes: number;
  clicks: number;
  callbacks: number;
  callback_by_type: Record<string, number>;
}

// ─── 趋势分析 ──────────────────────────────────

export interface TrendStats {
  days: TrendDay[];
}

export interface TrendDay {
  date: string;
  rta_requests: number;
  bid_yes: number;
  clicks: number;
  callbacks: number;
  supplement_pv: number;
}

// ─── 路由对比 ──────────────────────────────────

export interface CompareData {
  dimension: string;
  data: CompareItem[];
}

export interface CompareItem {
  dim_name: string;
  clicks: number;
  click_ok: number;
}

// ─── 曝光分析 ──────────────────────────────────

export interface ExposureStats {
  target_ctr: number;
  hourly_data: ExposureHourly[];
}

export interface ExposureHourly {
  hour: string;
  clicks: number;
  supplement_pv: number;
  ctr: number;
}

// ─── 系统设置 ──────────────────────────────────

export interface DiskStatus {
  usage_percent: number;
  status: 'normal' | 'warning' | 'critical' | 'emergency';
  tables: TableSize[];
}

export interface TableSize {
  table: string;
  rows: number;
  size_mb: number;
}

export interface CleanupLog {
  id: number;
  trigger_level: string;
  disk_usage: number;
  action_detail: string;
  freed_mb: number;
  created_at: string;
}

export interface RedisStatus {
  used_memory_human?: string;
  used_memory_peak_human?: string;
  connected_clients?: string;
  evicted_keys?: string;
  [key: string]: string | undefined;
}

export interface GlobalConfig {
  max_connections: number;
  max_connections_per_host: number;
  keepalive_timeout: number;
  fallback_status_code: number;
}

export interface ExposureConfig {
  enabled: boolean;
  target_ctr: number;
  max_supplement_per_req: number;
  min_clicks_before_start: number;
}

export interface OperationLog {
  id: number;
  user_id: number;
  action: string;
  target: string;
  detail: string;
  created_at: string;
}

// ─── 实时监控 ──────────────────────────────────

export interface MonitorData {
  status: 'ok' | 'warning' | 'critical';
  warnings: string[];
  qps: number;
  goroutines: number;
  mem_alloc_mb: number;
  mem_sys_mb: number;
  gc_pause_ms: number;
  gc_count: number;
  fd_count: number;
  load_avg_1: number;
  load_avg_5: number;
  load_avg_15: number;
  cpu_cores: number;
  redis: {
    connected_clients: number;
    used_memory_mb: number;
    pool_size: number;
    pool_hits: number;
    pool_misses: number;
  };
  mysql: {
    open_conns: number;
    in_use: number;
    max_open: number;
    idle: number;
  };
  nginx: {
    workers: number;
    worker_fds: number;
  };
  thresholds: {
    goroutines: { warn: number; critical: number };
    mem_mb: { warn: number; critical: number };
    fd: { warn: number; critical: number };
    qps: { warn: number; critical: number };
    load: { warn: number; critical: number };
    mysql_conn: { warn: number; critical: number };
  };
}
