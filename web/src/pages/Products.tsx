import { useState } from 'react';
import { Table, Button, Modal, Input, Select, Switch, Tag, Popconfirm, Typography, Space, Tooltip, Empty, App } from 'antd';
import { PlusOutlined, EditOutlined, DeleteOutlined } from '@ant-design/icons';
import { useQueryClient } from '@tanstack/react-query';
import { useApi, post, put, del } from '../api/hooks';
import type { Customer, Product } from '../api/types';
import { COLORS, pageTitleStyle } from '../theme';

const DOMAIN = 'https://rta.putup.asia';

export default function Products() {
  const { message } = App.useApp();
  const queryClient = useQueryClient();
  const [modalOpen, setModalOpen] = useState(false);
  const [editData, setEditData] = useState<Product | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [fv, setFv] = useState<Record<string, any>>({});

  const { data: customers = [] } = useApi<Customer[]>(['customers'], '/customers');
  const { data: products = [], isLoading } = useApi<Product[]>(['products'], '/products');

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['products'] });
    queryClient.invalidateQueries({ queryKey: ['plans'] });
  };

  const openCreate = () => { setEditData(null); setFv({ enabled: true, config: JSON.stringify({ callback_base_url: DOMAIN }, null, 2) }); setModalOpen(true); };
  const openEdit = (p: Product) => {
    setEditData(p);
    setFv({ customer_id: p.customer_id, name: p.name, config: typeof p.config === 'object' ? JSON.stringify(p.config, null, 2) : String(p.config), enabled: p.enabled });
    setModalOpen(true);
  };

  const handleSubmit = async () => {
    if (!fv.customer_id || !fv.name || !fv.config) { message.error('请填写必填项'); return; }
    setSubmitting(true);
    try {
      const payload = { ...fv };
      if (typeof payload.config === 'string') { try { payload.config = JSON.parse(payload.config); } catch { message.error('JSON 格式错误'); setSubmitting(false); return; } }
      if (editData) { await put(`/products/${editData.id}`, payload); message.success('更新成功'); }
      else { await post('/products', payload); message.success('创建成功'); }
      setModalOpen(false); invalidate();
    } catch { message.error('操作失败'); }
    setSubmitting(false);
  };

  const handleDelete = async (id: number) => {
    try { await del(`/products/${id}`); message.success('删除成功'); invalidate(); }
    catch { message.error('删除失败'); }
  };

  const set = (k: string, v: any) => setFv(prev => ({ ...prev, [k]: v }));

  const customerName = (id: number) => customers.find(c => c.id === id)?.name || `#${id}`;

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 16 }}>
        <Typography.Title level={4} style={{ ...pageTitleStyle, margin: 0 }}>产品管理</Typography.Title>
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新增产品</Button>
      </div>
      <Table<Product>
        dataSource={products}
        rowKey="id"
        loading={isLoading}
        size="small"
        pagination={{ pageSize: 20, showSizeChanger: true, showTotal: t => `共 ${t} 条` }}
        locale={{ emptyText: <Empty description="暂无产品" /> }}
        columns={[
          { title: 'ID', dataIndex: 'id', key: 'id', width: 60 },
          { title: '所属广告主', dataIndex: 'customer_id', key: 'customer_id', width: 120, render: (v: number) => customerName(v) },
          { title: '产品名称', dataIndex: 'name', key: 'name', width: 160 },
          { title: '配置', dataIndex: 'config', key: 'config', ellipsis: true, render: (v: any) => typeof v === 'object' ? JSON.stringify(v).substring(0, 80) : String(v).substring(0, 80) },
          { title: '状态', dataIndex: 'enabled', key: 'enabled', width: 80, render: (v: boolean) => <Tag color={v ? 'green' : 'default'}>{v ? '启用' : '停用'}</Tag> },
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
      <Modal title={editData ? '编辑产品' : '新增产品'} open={modalOpen} onCancel={() => setModalOpen(false)} onOk={handleSubmit} confirmLoading={submitting} width={600}>
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>所属广告主 *</label>
        <Select value={fv.customer_id} onChange={v => set('customer_id', v)} style={{ width: '100%', marginBottom: 12 }} options={customers.map(c => ({ value: c.id, label: c.name }))} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>产品名称 *</label>
        <Input value={fv.name || ''} onChange={e => set('name', e.target.value)} style={{ width: '100%', marginBottom: 12 }} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>产品配置 (JSON) *</label>
        <Input.TextArea rows={6} value={fv.config || ''} onChange={e => set('config', e.target.value)} style={{ width: '100%', marginBottom: 12 }} placeholder='{"fid":"3506","rta_id":"200034","token":"xxx"}' />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>启用</label>
        <Switch checked={fv.enabled !== false} onChange={v => set('enabled', v)} />
      </Modal>
    </div>
  );
}
