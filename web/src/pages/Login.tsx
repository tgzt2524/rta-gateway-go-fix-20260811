import { useState } from 'react';
import { Card, Button, Typography, Input, App } from 'antd';
import { LockOutlined, UserOutlined } from '@ant-design/icons';
import { useAuth } from '../stores/auth';
import { post } from '../api/hooks';
import type { LoginResponse } from '../api/types';
import { COLORS } from '../theme';

export default function Login() {
  const { message } = App.useApp();
  const { login } = useAuth();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [loading, setLoading] = useState(false);

  const handleLogin = async () => {
    if (!username || !password) {
      message.warning('请输入用户名和密码');
      return;
    }
    setLoading(true);
    try {
      const res = await post<LoginResponse>('/auth/login', { username, password });
      login(res.token, res.username);
      window.location.replace('/78kbaa1l/dashboard');
    } catch (err: any) {
      message.error('登录失败: ' + (err?.message || '未知错误'));
      setLoading(false);
    }
  };

  return (
    <div style={{
      minHeight: '100vh', display: 'flex', justifyContent: 'center',
      alignItems: 'center', background: 'linear-gradient(135deg, #f0f5ff 0%, #f5f5f5 100%)',
    }}>
      <Card style={{ width: 400, boxShadow: '0 4px 24px rgba(0,0,0,0.08)' }}
        styles={{ body: { padding: '32px 32px 24px' } }}>
        <div style={{ textAlign: 'center', marginBottom: 32 }}>
          <Typography.Title level={3} style={{ color: COLORS.textPrimary, marginBottom: 4 }}>
            RTA Gateway
          </Typography.Title>
          <Typography.Text style={{ color: COLORS.textTertiary }}>广告归因平台管理后台</Typography.Text>
        </div>
        <div style={{ marginBottom: 16 }}>
          <Input prefix={<UserOutlined />} placeholder="用户名" size="large"
            value={username} onChange={(e) => setUsername(e.target.value)} onPressEnter={handleLogin} />
        </div>
        <div style={{ marginBottom: 24 }}>
          <Input.Password prefix={<LockOutlined />} placeholder="密码" size="large"
            value={password} onChange={(e) => setPassword(e.target.value)} onPressEnter={handleLogin} />
        </div>
        <Button type="primary" size="large" block loading={loading} onClick={handleLogin}>登录</Button>
        <div style={{ textAlign: 'center', marginTop: 16 }}>
          <Typography.Text style={{ color: COLORS.textQuaternary, fontSize: 12 }}>
            RTA Gateway v2 · {new Date().getFullYear()}
          </Typography.Text>
        </div>
      </Card>
    </div>
  );
}
