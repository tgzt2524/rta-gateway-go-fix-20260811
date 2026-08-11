import { useState } from 'react';
import { Table, Button, Modal, Input, Select, Tag, Popconfirm, Typography, Space, Tooltip, Empty, App } from 'antd';
import { PlusOutlined, EditOutlined, DeleteOutlined } from '@ant-design/icons';
import { useQueryClient } from '@tanstack/react-query';
import { useApi, post, put, del } from '../api/hooks';
import type { Customer } from '../api/types';
import { COLORS, pageTitleStyle } from '../theme';

const ADAPTER_OPTIONS = [
  { value: 'weibo', label: '微博 (Protobuf)' },
  { value: 'youyou', label: '优优 (JSON+HMAC)' },
  { value: 'zhijie', label: '智节 (JSON+MD5)' },
];

export default function Customers() {
  const { message } = App.useApp();
  const queryClient = useQueryClient();
  const [modalOpen, setModalOpen] = useState(false);
  const [editData, setEditData] = useState<Customer | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [fv, setFv] = useState<Record<string, any>>({});

  const { data: customers = [], isLoading } = useApi<Customer[]>(['customers'], '/customers');

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['customers'] });
    queryClient.invalidateQueries({ queryKey: ['plans'] });
  };

  const openCreate = () => { setEditData(null); setFv({ adapter: 'weibo' }); setModalOpen(true); };
  const openEdit = (c: Customer) => { setEditData(c); setFv({ name: c.name, adapter: c.adapter, url: c.url }); setModalOpen(true); };

  const handleSubmit = async () => {
    if (!fv.name || !fv.adapter || !fv.url) { message.error('请填写必填项'); return; }
    setSubmitting(true);
    try {
      if (editData) { await put(`/customers/${editData.id}`, fv); message.success('更新成功'); }
      else { await post('/customers', fv); message.success('创建成功'); }
      setModalOpen(false); invalidate();
    } catch { message.error('操作失败'); }
    setSubmitting(false);
  };

  const handleDelete = async (id: number) => {
    try { await del(`/customers/${id}`); message.success('删除成功'); invalidate(); }
    catch { message.error('删除失败'); }
  };

  const set = (k: string, v: any) => setFv(prev => ({ ...prev, [k]: v }));

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 16 }}>
        <Typography.Title level={4} style={{ ...pageTitleStyle, margin: 0 }}>广告主管理</Typography.Title>
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新增广告主</Button>
      </div>
      <Table<Customer>
        dataSource={customers}
        rowKey="id"
        loading={isLoading}
        size="small"
        pagination={{ pageSize: 20, showSizeChanger: true, showTotal: t => `共 ${t} 条` }}
        locale={{ emptyText: <Empty description="暂无广告主" /> }}
        columns={[
          { title: 'ID', dataIndex: 'id', key: 'id', width: 60 },
          { title: '广告主名称', dataIndex: 'name', key: 'name', width: 160 },
          {
            title: '适配器', dataIndex: 'adapter', key: 'adapter', width: 160,
            filters: ADAPTER_OPTIONS.map(a => ({ text: a.label, value: a.value })),
            onFilter: (v, r) => r.adapter === v,
            render: (v: string) => <Tag color="blue">{v}</Tag>,
          },
          { title: 'RTA API 地址', dataIndex: 'url', key: 'url', ellipsis: true },
          {
            title: '操作', key: 'action', width: 120,
            render: (_, r) => (
              <Space>
                <Tooltip title="编辑">
                  <Button type="text" size="small" icon={<EditOutlined />} onClick={() => openEdit(r)} />
                </Tooltip>
                <Popconfirm title="确认删除？删除后其下产品和投放计划也将受影响。" onConfirm={() => handleDelete(r.id)}>
                  <Tooltip title="删除">
                    <Button type="text" size="small" danger icon={<DeleteOutlined />} />
                  </Tooltip>
                </Popconfirm>
              </Space>
            ),
          },
        ]}
      />
      <Modal title={editData ? '编辑广告主' : '新增广告主'} open={modalOpen} onCancel={() => setModalOpen(false)} onOk={handleSubmit} confirmLoading={submitting} width={500}>
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>广告主名称 *</label>
        <Input value={fv.name || ''} onChange={e => set('name', e.target.value)} style={{ width: '100%', marginBottom: 12 }} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>客户适配器 *</label>
        <Select value={fv.adapter} onChange={v => set('adapter', v)} style={{ width: '100%', marginBottom: 12 }} options={ADAPTER_OPTIONS} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>RTA API 地址 *</label>
        <Input value={fv.url || ''} onChange={e => set('url', e.target.value)} style={{ width: '100%' }} placeholder="https://..." />
      </Modal>
    </div>
  );
}
