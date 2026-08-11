import { useQuery, type UseQueryOptions } from '@tanstack/react-query';
import client from './client';

// ============================================================
// 通用 API 请求 Hook — 封装 react-query, 减少模板代码
// ============================================================

/** GET 请求 Hook */
export function useApi<T>(
  key: string[],
  url: string | null,
  options?: Omit<UseQueryOptions<T>, 'queryKey' | 'queryFn'>,
) {
  return useQuery<T>({
    queryKey: key,
    queryFn: async () => {
      if (!url) return null as unknown as T;
      const res = await client.get(url);
      return res as T;
    },
    enabled: !!url,
    refetchOnWindowFocus: false,
    ...options,
  });
}

/** 轮询 GET 请求 Hook (自动刷新) */
export function useApiPolling<T>(
  key: string[],
  url: string | null,
  intervalMs: number = 10000,
) {
  return useQuery<T>({
    queryKey: key,
    queryFn: async () => {
      if (!url) return null as unknown as T;
      const res = await client.get(url);
      return res as T;
    },
    enabled: !!url,
    refetchInterval: intervalMs,
    refetchOnWindowFocus: false,
  });
}

/** POST 请求工具函数 */
export async function post<T = unknown>(url: string, data?: unknown): Promise<T> {
  const res = await client.post(url, data);
  return res as T;
}

/** PUT 请求工具函数 */
export async function put<T = unknown>(url: string, data?: unknown): Promise<T> {
  const res = await client.put(url, data);
  return res as T;
}

/** DELETE 请求工具函数 */
export async function del<T = unknown>(url: string): Promise<T> {
  const res = await client.delete(url);
  return res as T;
}
