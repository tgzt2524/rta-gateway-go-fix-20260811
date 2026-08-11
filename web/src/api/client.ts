import axios, { type AxiosInstance, type AxiosResponse } from 'axios';
import type { ApiResponse } from './types';

// ============================================================
// axios 实例 — 全局配置 + JWT 拦截器 + 统一错误处理
// ============================================================

const TOKEN_KEY = 'rta_gateway_token';
const USERNAME_KEY = 'rta_gateway_username';

/** 获取本地存储的 token */
export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY);
}

/** 保存 token */
export function setToken(token: string, username: string): void {
  localStorage.setItem(TOKEN_KEY, token);
  localStorage.setItem(USERNAME_KEY, username);
}

/** 清除 token (退出登录) */
export function clearToken(): void {
  localStorage.removeItem(TOKEN_KEY);
  localStorage.removeItem(USERNAME_KEY);
}

/** 获取当前用户名 */
export function getUsername(): string | null {
  return localStorage.getItem(USERNAME_KEY);
}

// 创建 axios 实例
const client: AxiosInstance = axios.create({
  baseURL: '/api',
  timeout: 15000,
  headers: { 'Content-Type': 'application/json' },
});

// 请求拦截器 — 注入 JWT
client.interceptors.request.use((config) => {
  const token = getToken();
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

// 响应拦截器 — 统一解包 + 错误处理
client.interceptors.response.use(
  (response: AxiosResponse<ApiResponse>) => {
    const res = response.data;
    // 后端约定: code=0 表示成功
    if (res.code === 0) {
      return res.data as any;
    }
    // 业务错误 — token过期/无效时跳转登录
    if (res.msg && (res.msg.includes('token') || res.msg.includes('未登录'))) {
      clearToken();
      window.location.href = '/login';
      return Promise.reject(new Error(res.msg));
    }
    console.error(res.msg || '请求失败');
    return Promise.reject(new Error(res.msg || '请求失败'));
  },
  (error) => {
    // HTTP 错误
    if (error.response) {
      const status = error.response.status;
      if (status === 401) {
        clearToken();
        window.location.href = '/login';
      }
      const msg = error.response.data?.msg || `服务器错误 (${status})`;
      console.error(msg);
      return Promise.reject(new Error(msg));
    } else if (error.code === 'ECONNABORTED') {
      console.error('请求超时, 请稍后重试');
    } else {
      console.error('网络异常, 请检查连接');
    }
    return Promise.reject(error);
  },
);

export default client;
