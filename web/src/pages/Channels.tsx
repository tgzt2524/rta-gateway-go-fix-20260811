import { useState } from 'react';
import { Table, Button, Modal, Input, Select, Switch, Tag, Popconfirm, Typography, Space, Tooltip, Empty, App } from 'antd';
import { PlusOutlined, EditOutlined, DeleteOutlined } from '@ant-design/icons';
import { useQueryClient } from '@tanstack/react-query';
import { useApi, post, put, del } from '../api/hooks';
import type { Channel } from '../api/types';
import { COLORS, pageTitleStyle } from '../theme';

export default function Channels() {
  const { message } = App.useApp();
  const queryClient = useQueryClient();
  const [modalOpen, setModalOpen] = useState(false);
  const [editData, setEditData] = useState<Channel | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [fv, setFv] = useState<Record<string, any>>({});

  const { data: channels = [], isLoading } = useApi<Channel[]>(['channels'], '/channels');

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['channels'] });
    queryClient.invalidateQueries({ queryKey: ['plans'] });
  };

  const openCreate = () => { setEditData(null); setFv({ protocol: 'protobuf', method: 'POST', enabled: true }); setModalOpen(true); };
  const openEdit = (c: Channel) => {
    setEditData(c);
    setFv({ name: c.name, display_name: c.display_name, protocol: c.protocol, method: c.method, adapter_name: c.adapter_name, enabled: c.enabled, click_param_map: c.click_param_map, callback_params: c.callback_params });
    setModalOpen(true);
  };

  const handleSubmit = async () => {
    if (!fv.name || !fv.protocol) { message.error('请填写必填项'); return; }
    setSubmitting(true);
    try {
      if (editData) { await put(`/channels/${editData.id}`, fv); message.success('更新成功'); }
      else { await post('/channels', fv); message.success('创建成功'); }
      setModalOpen(false); invalidate();
    } catch { message.error('操作失败'); }
    setSubmitting(false);
  };

  const handleDelete = async (id: number) => {
    try { await del(`/channels/${id}`); message.success('删除成功'); invalidate(); }
    catch { message.error('删除失败'); }
  };

  const set = (k: string, v: any) => setFv(prev => ({ ...prev, [k]: v }));

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 16 }}>
        <Typography.Title level={4} style={{ ...pageTitleStyle, margin: 0 }}>媒体管理</Typography.Title>
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新增媒体</Button>
      </div>
      <Table<Channel>
        dataSource={channels}
        rowKey="id"
        loading={isLoading}
        size="small"
        pagination={{ pageSize: 20, showSizeChanger: true, showTotal: t => `共 ${t} 条` }}
        locale={{ emptyText: <Empty description="暂无媒体" /> }}
        columns={[
          { title: 'ID', dataIndex: 'id', key: 'id', width: 60 },
          { title: '媒体名称', dataIndex: 'name', key: 'name', width: 120 },
          { title: '显示名称', dataIndex: 'display_name', key: 'display_name', width: 120 },
          { title: '协议', dataIndex: 'protocol', key: 'protocol', width: 100, render: (v: string) => <Tag>{v}</Tag> },
          { title: '请求方式', dataIndex: 'method', key: 'method', width: 80 },
          { title: '适配器', dataIndex: 'adapter_name', key: 'adapter_name', width: 100 },
          {
            title: '状态', dataIndex: 'enabled', key: 'enabled', width: 80,
            render: (v: boolean) => <Tag color={v ? 'green' : 'default'}>{v ? '启用' : '停用'}</Tag>,
          },
          {
            title: '操作', key: 'action', width: 120,
            render: (_, r) => (
              <Space>
                <Tooltip title="编辑">
                  <Button type="text" size="small" icon={<EditOutlined />} onClick={() => openEdit(r)} />
                </Tooltip>
                <Popconfirm title="确认删除？" onConfirm={() => handleDelete(r.id)}>
                  <Tooltip title="删除">
                    <Button type="text" size="small" danger icon={<DeleteOutlined />} />
                  </Tooltip>
                </Popconfirm>
              </Space>
            ),
          },
        ]}
      />
      <Modal title={editData ? '编辑媒体' : '新增媒体'} open={modalOpen} onCancel={() => setModalOpen(false)} onOk={handleSubmit} confirmLoading={submitting} width={500}>
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>媒体名称 *</label>
        <Input value={fv.name || ''} onChange={e => set('name', e.target.value)} style={{ width: '100%', marginBottom: 12 }} placeholder="如: qtt" />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>显示名称</label>
        <Input value={fv.display_name || ''} onChange={e => set('display_name', e.target.value)} style={{ width: '100%', marginBottom: 12 }} placeholder="如: 趣头条" />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>协议类型 *</label>
        <Select value={fv.protocol} onChange={v => set('protocol', v)} style={{ width: '100%', marginBottom: 12 }} options={[{ value: 'protobuf', label: 'Protobuf' }, { value: 'json', label: 'JSON' }, { value: 'get_params', label: 'GET参数' }]} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>请求方式</label>
        <Select value={fv.method || 'POST'} onChange={v => set('method', v)} style={{ width: '100%', marginBottom: 12 }} options={[{ value: 'POST', label: 'POST' }, { value: 'GET', label: 'GET' }]} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>适配器名称</label>
        <Input value={fv.adapter_name || ''} onChange={e => set('adapter_name', e.target.value)} style={{ width: '100%', marginBottom: 12 }} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>启用</label>
        <Switch checked={fv.enabled !== false} onChange={v => set('enabled', v)} />
      </Modal>
    </div>
  );
}
