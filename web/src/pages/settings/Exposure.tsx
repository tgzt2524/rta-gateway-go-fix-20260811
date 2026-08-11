import { useEffect, useState } from 'react';
import { Card, Form, Switch, InputNumber, Button, Typography, App } from 'antd';
import { useApi, put } from '../../api/hooks';
import type { ExposureConfig } from '../../api/types';
import { cardStyle, pageTitleStyle } from '../../theme';

export default function SettingsExposure() {
  const { message } = App.useApp();
  const { data } = useApi<ExposureConfig>(['sys-exposure'], '/system/exposure');
  const [form] = Form.useForm();
  const [saving, setSaving] = useState(false);

  useEffect(() => { if (data) form.setFieldsValue(data); }, [data, form]);

  const onSave = async () => {
    const values = await form.validateFields();
    setSaving(true);
    try { await put('/system/exposure', values); message.success('曝光配置已保存'); }
    catch { message.error('保存失败'); }
    setSaving(false);
  };

  return (
    <div>
      <Typography.Title level={4} style={pageTitleStyle}>曝光配置</Typography.Title>
      <Card style={{ ...cardStyle, maxWidth: 500 }}>
        <Form form={form} layout="vertical">
          <Form.Item label="启用" name="enabled" valuePropName="checked"><Switch /></Form.Item>
          <Form.Item label="目标CTR(%)" name="target_ctr"><InputNumber min={1} max={100} step={0.1} style={{ width: '100%' }} /></Form.Item>
          <Form.Item label="单次最大补发PV" name="max_supplement_per_req"><InputNumber min={1} max={20} style={{ width: '100%' }} /></Form.Item>
          <Form.Item label="冷启动点击数" name="min_clicks_before_start"><InputNumber min={0} max={1000} style={{ width: '100%' }} /></Form.Item>
          <Form.Item><Button type="primary" onClick={onSave} loading={saving}>保存</Button></Form.Item>
        </Form>
      </Card>
    </div>
  );
}
