import { getToken } from './client';

// ===== 类型定义 =====

export interface ChatMessageData {
  role: 'user' | 'assistant';
  content: string;
  type?: 'text' | 'tool';
  toolName?: string;
  toolStatus?: string;
  toolResult?: unknown;
}

export interface PageContext {
  path: string;
  title: string;
  params: Record<string, unknown>;
}

interface SSECallbacks {
  onToken: (text: string) => void;
  onTool: (data: { name: string; status: string; result?: unknown }) => void;
  onDone: (data: { conversation_id: string }) => void;
  onError: (msg: string) => void;
}

// ===== SSE 流式对话 =====

export async function streamChat(
  message: string,
  conversationId: string,
  pageContext: PageContext,
  callbacks: SSECallbacks,
): Promise<void> {
  const token = getToken();
  if (!token) {
    callbacks.onError('未登录');
    return;
  }

  const resp = await fetch('/api/chat', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({
      message,
      conversation_id: conversationId,
      page_context: pageContext,
    }),
  });

  if (!resp.ok) {
    callbacks.onError(`HTTP ${resp.status}`);
    return;
  }

  // Check if this is a JSON error response (not SSE)
  const contentType = resp.headers.get('Content-Type') || '';
  if (contentType.includes('application/json')) {
    const data = await resp.json();
    callbacks.onError(data.msg || data.message || 'AI 助手不可用');
    return;
  }

  const reader = resp.body!.getReader();
  const decoder = new TextDecoder();
  let buffer = '';

  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;

    buffer += decoder.decode(value, { stream: true });

    // 解析 SSE: "event: xxx\ndata: {...}\n\n"
    const events = buffer.split('\n\n');
    buffer = events.pop() || '';

    for (const eventStr of events) {
      const lines = eventStr.split('\n');
      let eventType = '';
      let dataStr = '';
      for (const line of lines) {
        if (line.startsWith('event: ')) eventType = line.slice(7);
        if (line.startsWith('data: ')) dataStr = line.slice(6);
      }
      if (!eventType || !dataStr) continue;

      try {
        const data = JSON.parse(dataStr);
        switch (eventType) {
          case 'token': callbacks.onToken(data.text); break;
          case 'tool': callbacks.onTool(data); break;
          case 'done': callbacks.onDone(data); break;
          case 'error': callbacks.onError(data.message); break;
        }
      } catch {
        // ignore parse errors
      }
    }
  }
}
