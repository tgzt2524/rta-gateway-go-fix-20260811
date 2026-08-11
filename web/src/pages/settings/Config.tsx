import { useEffect, useState } from 'react';
import { Card, Form, InputNumber, Button, Typography, App } from 'antd';
import { useApi, put } from '../../api/hooks';
import type { GlobalConfig } from '../../api/types';
import { cardStyle, pageTitleStyle } from '../../theme';

export default function SettingsConfig() {
  const { message } = App.useApp();
  const { data } = useApi<GlobalConfig>(['sys-config'], '/system/config');
  const [form] = Form.useForm();
  const [saving, setSaving] = useState(false);

  useEffect(() => { if (data) form.setFieldsValue(data); }, [data, form]);

  const onSave = async () => {
    const values = await form.validateFields();
    setSaving(true);
    try { await put('/system/config', values); message.success('配置已保存'); }
    catch { message.error('保存失败'); }
    setSaving(false);
  };

  return (
    <div>
      <Typography.Title level={4} style={pageTitleStyle}>全局配置</Typography.Title>
      <Card style={{ ...cardStyle, maxWidth: 500 }}>
        <Form form={form} layout="vertical">
          <Form.Item label="最大连接数" name="max_connections"><InputNumber min={100} max={10000} style={{ width: '100%' }} /></Form.Item>
          <Form.Item label="每主机最大连接" name="max_connections_per_host"><InputNumber min={10} max={5000} style={{ width: '100%' }} /></Form.Item>
          <Form.Item label="Keepalive超时(秒)" name="keepalive_timeout"><InputNumber min={5} max={120} style={{ width: '100%' }} /></Form.Item>
          <Form.Item label="降级状态码" name="fallback_status_code"><InputNumber min={200} max={500} style={{ width: '100%' }} /></Form.Item>
          <Form.Item><Button type="primary" onClick={onSave} loading={saving}>保存</Button></Form.Item>
        </Form>
      </Card>
    </div>
  );
}
