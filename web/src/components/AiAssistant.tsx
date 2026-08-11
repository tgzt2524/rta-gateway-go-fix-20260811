import { useState, useRef, useEffect, type JSX } from 'react';
import { Button, Input, Spin, Tag, Collapse } from 'antd';
import {
  RobotOutlined,
  CloseOutlined,
  SendOutlined,
  UserOutlined,
  ToolOutlined,
  PlusOutlined,
  DatabaseOutlined,
  FundOutlined,
  HeartOutlined,
  CheckCircleOutlined,
  WarningOutlined,
  CloseCircleOutlined,
} from '@ant-design/icons';
import { useLocation } from 'react-router-dom';
import { streamChat, type ChatMessageData, type PageContext } from '../api/chat';

const STORAGE_KEY = 'rta_ai_messages';
const CONV_KEY = 'rta_ai_conv_id';

export default function AiAssistant(): JSX.Element {
  const [open, setOpen] = useState(false);
  const [messages, setMessages] = useState<ChatMessageData[]>([]);
  const [input, setInput] = useState('');
  const [loading, setLoading] = useState(false);
  const [conversationId, setConversationId] = useState('');
  const location = useLocation();
  const scrollRef = useRef<HTMLDivElement>(null);
  const initializedRef = useRef(false);

  // 启动时从 localStorage 恢复对话
  useEffect(() => {
    if (initializedRef.current) return;
    initializedRef.current = true;
    try {
      const saved = localStorage.getItem(STORAGE_KEY);
      if (saved) {
        const parsed = JSON.parse(saved);
        if (Array.isArray(parsed)) setMessages(parsed);
      }
      const conv = localStorage.getItem(CONV_KEY);
      if (conv) setConversationId(conv);
    } catch {
      // ignore
    }
  }, []);

  // 保存对话到 localStorage
  useEffect(() => {
    if (initializedRef.current && messages.length > 0) {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(messages));
      if (conversationId) localStorage.setItem(CONV_KEY, conversationId);
    }
  }, [messages, conversationId]);

  // 自动滚动到底部
  useEffect(() => {
    if (scrollRef.current) {
      scrollRef.current.scrollTop = scrollRef.current.scrollHeight;
    }
  }, [messages, loading]);

  const getPageContext = (): PageContext => ({
    path: location.pathname,
    title: document.title,
    params: {},
  });

  // 新对话
  const handleNewChat = (): void => {
    setMessages([]);
    setConversationId('');
    localStorage.removeItem(STORAGE_KEY);
    localStorage.removeItem(CONV_KEY);
  };

  const handleSend = async (text?: string): Promise<void> => {
    const msg = (text ?? input).trim();
    if (!msg || loading) return;

    setMessages((prev) => [...prev, { role: 'user', content: msg, type: 'text' }]);
    setInput('');
    setLoading(true);

    await streamChat(msg, conversationId, getPageContext(), {
      onToken: (t) => {
        setMessages((prev) => {
          const copy = [...prev];
          const last = copy[copy.length - 1];
          if (last && last.role === 'assistant' && last.type === 'text') {
            copy[copy.length - 1].content += t;
          } else {
            copy.push({ role: 'assistant', content: t, type: 'text' });
          }
          return copy;
        });
      },
      onTool: (data) => {
        setMessages((prev) => {
          const copy = [...prev];
          if (data.status === 'running') {
            copy.push({
              role: 'assistant', content: '', type: 'tool',
              toolName: data.name, toolStatus: 'running',
            });
          } else {
            for (let i = copy.length - 1; i >= 0; i--) {
              const m = copy[i];
              if (m.type === 'tool' && m.toolName === data.name && m.toolStatus === 'running') {
                copy[i] = {
                  ...m,
                  toolStatus: data.status,
                  toolResult: data.result,
                };
                break;
              }
            }
          }
          return copy;
        });
      },
      onDone: (data) => {
        if (data.conversation_id) setConversationId(data.conversation_id);
      },
      onError: (msg) => {
        setMessages((prev) => {
          const copy = [...prev];
          const last = copy[copy.length - 1];
          if (last && last.role === 'assistant' && last.type === 'text' && last.content === '') {
            copy[copy.length - 1].content = `❌ ${msg}`;
          } else {
            copy.push({ role: 'assistant', content: `❌ ${msg}`, type: 'text' });
          }
          return copy;
        });
      },
    }).catch(() => {
      // network error — ensure loading is cleared
    });

    setLoading(false);
  };

  // ===== 各工具结果格式化渲染 =====

  const renderToolResult = (toolName: string, result: unknown): JSX.Element | null => {
    if (!result) return null;
    const data = result as Record<string, unknown>;

    // query_stats → 数字卡片
    if (toolName === 'query_stats') {
      const items = [
        { label: 'RTA请求', value: String(data.rta_requests ?? data.total ?? '-') },
        { label: '竞价率', value: String(data.bid_rate ?? '-') },
        { label: '超时率', value: String(data.timeout_rate ?? '-') },
        { label: '点击', value: String(data.click_total ?? data.clicks ?? '-') },
        { label: '转化率', value: String(data.conv_rate ?? '-') },
        { label: '转化', value: String(data.callback_total ?? data.callbacks ?? '-') },
      ];
      return (
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 6, marginTop: 4 }}>
          {items.map((it) => (
            <div key={it.label} style={{
              background: '#fff', borderRadius: 6, padding: '6px 8px', textAlign: 'center',
              border: '1px solid #f0f0f0',
            }}>
              <div style={{ fontSize: 11, color: '#999' }}>{it.label}</div>
              <div style={{ fontSize: 16, fontWeight: 600, color: '#1677ff' }}>{it.value}</div>
            </div>
          ))}
        </div>
      );
    }

    // diagnose_route → 结论卡片
    if (toolName === 'diagnose_route') {
      const status = String(data.status ?? '');
      const icon = status.includes('✅') ? <CheckCircleOutlined style={{ color: '#52c41a' }} />
        : status.includes('❌') ? <CloseCircleOutlined style={{ color: '#ff4d4f' }} />
        : <WarningOutlined style={{ color: '#faad14' }} />;
      const issues = (data.issues as string[]) ?? [];
      const healthy = (data.healthy as string[]) ?? [];
      return (
        <div style={{ marginTop: 4 }}>
          <div style={{
            display: 'flex', alignItems: 'center', gap: 6,
            background: status.includes('✅') ? '#f6ffed' : status.includes('❌') ? '#fff2f0' : '#fffbe6',
            borderRadius: 6, padding: '8px 10px', fontWeight: 600, fontSize: 14,
          }}>
            {icon} {status}
          </div>
          {issues.length > 0 && (
            <div style={{ marginTop: 6 }}>
              <div style={{ fontSize: 12, color: '#ff4d4f', fontWeight: 600, marginBottom: 4 }}>发现的问题：</div>
              {issues.map((iss, i) => (
                <div key={i} style={{ fontSize: 12, color: '#ff4d4f', padding: '2px 0' }}>• {iss}</div>
              ))}
            </div>
          )}
          {healthy.length > 0 && (
            <div style={{ marginTop: 6 }}>
              <div style={{ fontSize: 12, color: '#52c41a', fontWeight: 600, marginBottom: 4 }}>正常项：</div>
              {healthy.map((h, i) => (
                <div key={i} style={{ fontSize: 12, color: '#52c41a', padding: '2px 0' }}>• {h}</div>
              ))}
            </div>
          )}
        </div>
      );
    }

    // query_routes → 表格
    if (toolName === 'query_routes' || toolName === 'query_clicks' || toolName === 'query_conversions') {
      const rows = (toolName === 'query_routes'
        ? data.routes
        : toolName === 'query_clicks' ? (data as Record<string, unknown>).clicks : (data as Record<string, unknown>).conversions) as Record<string, unknown>[] | undefined;
      if (Array.isArray(rows) && rows.length > 0) {
        const keys = Object.keys(rows[0]).slice(0, 5);
        return (
          <div style={{ marginTop: 6, overflowX: 'auto' }}>
            <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 12 }}>
              <thead>
                <tr>
                  {keys.map((k) => (
                    <th key={k} style={{ borderBottom: '1px solid #e8e8e8', textAlign: 'left', padding: '4px 6px', color: '#666' }}>{k}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {rows.slice(0, 20).map((row, i) => (
                  <tr key={i}>
                    {keys.map((k) => (
                      <td key={k} style={{ borderBottom: '1px solid #f5f5f5', padding: '4px 6px', whiteSpace: 'nowrap' }}>
                        {typeof row[k] === 'object' ? JSON.stringify(row[k]) : String(row[k] ?? '')}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
            {rows.length > 20 && <div style={{ fontSize: 11, color: '#999', marginTop: 4 }}>共 {rows.length} 条，显示前 20 条</div>}
          </div>
        );
      }
    }

    // 其他 → 折叠 JSON
    return (
      <Collapse
        ghost
        size="small"
        items={[{
          key: 'details',
          label: <span style={{ fontSize: 12, color: '#1677ff' }}>查看详情</span>,
          children: (
            <pre style={{
              margin: 0, maxHeight: 200, overflow: 'auto',
              fontSize: 11, whiteSpace: 'pre-wrap', wordBreak: 'break-all',
            }}>
              {typeof result === 'string' ? result : JSON.stringify(result, null, 2)}
            </pre>
          ),
        }]}
        style={{ marginTop: 4 }}
      />
    );
  };

  // ===== 渲染 =====

  const renderMessage = (msg: ChatMessageData, idx: number): JSX.Element => {
    if (msg.type === 'tool') {
      const isDone = msg.toolStatus === 'done';
      const isError = msg.toolStatus === 'error';
      const borderColor = isError ? '#ff4d4f' : isDone ? '#d9f7be' : '#e6f4ff';
      const bgColor = isError ? '#fff2f0' : isDone ? '#f6ffed' : '#f0f7ff';
      return (
        <div key={idx} style={{ margin: '6px 0', display: 'flex', gap: '6px', alignItems: 'flex-start' }}>
          <ToolOutlined style={{ color: '#1677ff', marginTop: 6 }} />
          <div style={{
            background: bgColor, borderRadius: 8, padding: '8px 12px',
            fontSize: 13, maxWidth: 320, border: `1px solid ${borderColor}`, flex: 1,
          }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 4 }}>
              <span style={{ fontWeight: 500 }}>⚙ {msg.toolName}</span>
              <Tag
                color={isError ? 'red' : isDone ? 'green' : 'blue'}
                style={{ marginLeft: 8, fontSize: 11 }}
              >
                {msg.toolStatus}
              </Tag>
            </div>
            {isDone && msg.toolResult != null && renderToolResult(msg.toolName!, msg.toolResult)}
          </div>
        </div>
      );
    }

    const isUser = msg.role === 'user';
    return (
      <div key={idx} style={{
        margin: '6px 0', display: 'flex', gap: '8px',
        flexDirection: isUser ? 'row-reverse' : 'row',
      }}>
        <div style={{
          width: 28, height: 28, borderRadius: '50%', flexShrink: 0,
          display: 'flex', alignItems: 'center', justifyContent: 'center',
          background: isUser ? '#1677ff' : '#52c41a', color: '#fff', fontSize: 14,
        }}>
          {isUser ? <UserOutlined /> : <RobotOutlined />}
        </div>
        <div style={{
          maxWidth: 300, padding: '8px 12px', borderRadius: 8,
          background: isUser ? '#1677ff' : '#f5f5f5',
          color: isUser ? '#fff' : '#333',
          fontSize: 14, lineHeight: 1.6,
          whiteSpace: 'pre-wrap', wordBreak: 'break-word',
        }}>
          {msg.content || ''}
        </div>
      </div>
    );
  };

  // 快捷操作
  const quickActions = [
    { label: '📊 今日数据概览', text: '今天的统计数据是多少？按路由汇总' },
    { label: '⚙️ 系统状态', text: '现在系统状态怎么样？' },
    { label: '🔍 路由配置', text: '有哪些路由配置？' },
    { label: '🩺 链路诊断', text: '帮我诊断智节的链路是否正常' },
  ];

  if (!open) {
    return (
      <Button
        type="primary"
        shape="circle"
        icon={<RobotOutlined />}
        onClick={() => setOpen(true)}
        style={{
          position: 'fixed', right: 24, bottom: 24, zIndex: 1000,
          width: 52, height: 52, fontSize: 22,
          boxShadow: '0 4px 12px rgba(22,119,255,0.4)',
        }}
      />
    );
  }

  return (
    <div style={{
      position: 'fixed', right: 24, bottom: 24,
      width: 380, height: 560,
      background: '#fff', borderRadius: 12,
      boxShadow: '0 8px 32px rgba(0,0,0,0.15)',
      zIndex: 1000, display: 'flex', flexDirection: 'column',
      overflow: 'hidden',
    }}>
      {/* 标题栏 */}
      <div style={{
        padding: '10px 16px', background: '#1677ff', color: '#fff',
        display: 'flex', justifyContent: 'space-between', alignItems: 'center',
        flexShrink: 0,
      }}>
        <span style={{ fontWeight: 600, fontSize: 15 }}>
          <RobotOutlined style={{ marginRight: 8 }} />
          智能助手
        </span>
        <div>
          <Button
            type="text" size="small" icon={<PlusOutlined />}
            title="新对话"
            onClick={handleNewChat}
            style={{ color: '#fff' }}
          />
          <Button
            type="text" size="small" icon={<CloseOutlined />}
            onClick={() => setOpen(false)}
            style={{ color: '#fff' }}
          />
        </div>
      </div>

      {/* 消息列表 */}
      <div ref={scrollRef} style={{
        flex: 1, overflow: 'auto', padding: '12px 16px',
        background: '#fafafa',
      }}>
        {messages.length === 0 && (
          <div style={{ textAlign: 'center', marginTop: 24 }}>
            <span style={{ fontSize: 36 }}>🤖</span>
            <div style={{ color: '#333', marginTop: 8, fontWeight: 600 }}>你好！我是 RTA Gateway 智能助手</div>
            <div style={{ color: '#999', marginTop: 4, fontSize: 13 }}>可以问我数据、排查问题、查知识库</div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8, marginTop: 16, padding: '0 20px' }}>
              {quickActions.map((qa) => (
                <Button
                  key={qa.label}
                  onClick={() => void handleSend(qa.text)}
                  style={{ textAlign: 'left', width: '100%' }}
                >
                  {qa.label}
                </Button>
              ))}
            </div>
          </div>
        )}
        {messages.map(renderMessage)}
        {loading && (
          <div style={{ textAlign: 'center', padding: 8 }}>
            <Spin size="small" />
          </div>
        )}
      </div>

      {/* 输入框 */}
      <div style={{
        padding: '12px 16px', borderTop: '1px solid #f0f0f0',
        flexShrink: 0, display: 'flex', gap: 8,
      }}>
        <Input.TextArea
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onPressEnter={(e) => {
            if (!e.shiftKey) {
              e.preventDefault();
              void handleSend();
            }
          }}
          placeholder="输入消息..."
          autoSize={{ minRows: 1, maxRows: 3 }}
          style={{ flex: 1 }}
        />
        <Button
          type="primary"
          icon={<SendOutlined />}
          onClick={() => void handleSend()}
          loading={loading}
        />
      </div>
    </div>
  );
}