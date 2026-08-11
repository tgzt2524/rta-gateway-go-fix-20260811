import { useState, useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import { Table, Button, Modal, Input, InputNumber, Select, Switch, Tag, Popconfirm, Typography, Space, Tooltip, Empty, App } from 'antd';
import { PlusOutlined, EditOutlined, DeleteOutlined } from '@ant-design/icons';
import { useQueryClient } from '@tanstack/react-query';
import { useApi, post, put, del } from '../api/hooks';
import type { Channel, Customer, DeliveryPlan } from '../api/types';
import { COLORS, pageTitleStyle } from '../theme';

const DOMAIN = 'https://rta.putup.asia';

interface FlatPlan extends DeliveryPlan {
  customer_id?: number;
  customer_name?: string;
  product_name?: string;
}

export default function Plans() {
  const { message } = App.useApp();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [modalOpen, setModalOpen] = useState(false);
  const [editData, setEditData] = useState<FlatPlan | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [togglingId, setTogglingId] = useState<number | null>(null);
  const [fv, setFv] = useState<Record<string, any>>({});

  const { data: channels = [] } = useApi<Channel[]>(['channels'], '/channels');
  const { data: plansTree = [], isLoading } = useApi<Customer[]>(['plans'], '/plans');

  // 扁平化投放计划列表
  const flatPlans = useMemo<FlatPlan[]>(() => {
    return (plansTree || []).flatMap(c =>
      (c.products || []).flatMap(p =>
        (p.plans || []).map(pl => ({
          ...pl,
          customer_id: c.id,
          customer_name: c.name,
          product_name: p.name,
          product_id: p.id,
        }))
      )
    );
  }, [plansTree]);

  // 所有产品 (用于新增投放时选择)
  const allProducts = useMemo(() => {
    return (plansTree || []).flatMap(c => (c.products || []).map(p => ({ id: p.id, name: `${c.name} / ${p.name}`, customer_id: c.id })));
  }, [plansTree]);

  const invalidate = () => { queryClient.invalidateQueries({ queryKey: ['plans'] }); };

  const openCreate = () => {
    setEditData(null);
    const qtt = channels.find(c => c.name === 'qtt');
    setFv({ method: 'POST', timeout_ms: 200, enabled: true, channel_id: qtt?.id || 1 });
    setModalOpen(true);
  };
  const openEdit = (p: FlatPlan) => {
    setEditData(p);
    setFv({ product_id: p.product_id, channel_id: p.channel_id, name: p.name, delivery_fid: p.delivery_fid, method: p.method, timeout_ms: p.timeout_ms, enabled: p.enabled, test_config: p.test_config });
    setModalOpen(true);
  };

  const handleSubmit = async () => {
    if (!fv.product_id || !fv.channel_id || !fv.name || !fv.delivery_fid) { message.error('请填写必填项'); return; }
    setSubmitting(true);
    try {
      if (editData) { await put(`/plans/${editData.id}`, fv); message.success('更新成功'); }
      else { await post('/plans', fv); message.success('创建成功'); }
      setModalOpen(false); invalidate();
    } catch { message.error('操作失败'); }
    setSubmitting(false);
  };

  const handleToggle = async (id: number) => {
    setTogglingId(id);
    try { await post(`/plans/${id}/toggle`, {}); message.success('操作成功'); invalidate(); }
    catch { message.error('操作失败'); }
    setTogglingId(null);
  };

  const handleDelete = async (id: number) => {
    try { await del(`/plans/${id}`); message.success('删除成功'); invalidate(); }
    catch { message.error('删除失败'); }
  };

  const set = (k: string, v: any) => setFv(prev => ({ ...prev, [k]: v }));

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 16 }}>
        <Typography.Title level={4} style={{ ...pageTitleStyle, margin: 0 }}>投放计划管理</Typography.Title>
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新增投放</Button>
      </div>
      <Table<FlatPlan>
        dataSource={flatPlans}
        rowKey="id"
        loading={isLoading}
        size="small"
        scroll={{ x: 900 }}
        pagination={{ pageSize: 20, showSizeChanger: true, showTotal: t => `共 ${t} 条` }}
        locale={{ emptyText: <Empty description="暂无投放计划" /> }}
        columns={[
          { title: 'ID', dataIndex: 'id', key: 'id', width: 60 },
          { title: '广告主', dataIndex: 'customer_name', key: 'customer_name', width: 100 },
          { title: '产品', dataIndex: 'product_name', key: 'product_name', width: 120 },
          { title: '计划名称', dataIndex: 'name', key: 'name', width: 160, render: (v: string, r) => <a onClick={() => navigate(`/plan/${r.id}`)}>{v}</a> },
          { title: 'RTA路径', dataIndex: 'rta_path', key: 'rta_path', width: 180, ellipsis: true, render: (v: string) => <Typography.Text style={{ color: COLORS.primary, fontSize: 12 }}>{v}</Typography.Text> },
          { title: '媒体', dataIndex: 'channel_name', key: 'channel_name', width: 80, render: (v: string) => v ? <Tag>{v}</Tag> : '-' },
          { title: '超时', dataIndex: 'timeout_ms', key: 'timeout_ms', width: 70, render: (v: number) => `${v}ms` },
          {
            title: '状态', dataIndex: 'enabled', key: 'enabled', width: 80,
            filters: [{ text: '运行中', value: true }, { text: '已停止', value: false }],
            onFilter: (v, r) => r.enabled === v,
            render: (v: boolean, r) => <Switch size="small" checked={v} loading={togglingId === r.id} onChange={() => handleToggle(r.id)} />,
          },
          {
            title: '操作', key: 'action', width: 130,
            render: (_, r) => (
              <Space>
                <Button type="link" size="small" onClick={() => navigate(`/plan/${r.id}`)}>详情</Button>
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
      <Modal title={editData ? '编辑投放计划' : '新增投放计划'} open={modalOpen} onCancel={() => setModalOpen(false)} onOk={handleSubmit} confirmLoading={submitting} width={600}>
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>所属产品 *</label>
        <Select value={fv.product_id} onChange={v => set('product_id', v)} style={{ width: '100%', marginBottom: 12 }} options={allProducts.map(p => ({ value: p.id, label: p.name }))} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>所属媒体 *</label>
        <Select value={fv.channel_id} onChange={v => set('channel_id', v)} style={{ width: '100%', marginBottom: 12 }} options={channels.map(c => ({ value: c.id, label: c.display_name || c.name }))} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>计划名称 *</label>
        <Input value={fv.name || ''} onChange={e => set('name', e.target.value)} style={{ width: '100%', marginBottom: 12 }} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>投放ID (delivery_fid) *</label>
        <Input value={fv.delivery_fid || ''} onChange={e => set('delivery_fid', e.target.value)} style={{ width: '100%', marginBottom: 12 }} />
        {fv.delivery_fid && fv.channel_id && (() => {
          const ch = channels.find(c => c.id === fv.channel_id);
          const previewPath = `/rta/${ch?.name || 'qtt'}/${fv.delivery_fid}`;
          return (
            <div style={{ padding: 12, background: COLORS.bgPage, borderRadius: 6, marginBottom: 12 }}>
              <div style={{ color: COLORS.textTertiary, fontSize: 11, marginBottom: 4 }}>RTA 路径预览:</div>
              <div style={{ color: COLORS.primary, fontSize: 12, wordBreak: 'break-all' }}>{DOMAIN}{previewPath}</div>
            </div>
          );
        })()}
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>请求方式</label>
        <Select value={fv.method || 'POST'} onChange={v => set('method', v)} style={{ width: '100%', marginBottom: 12 }} options={[{ value: 'POST', label: 'POST' }, { value: 'GET', label: 'GET' }]} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>超时(ms)</label>
        <InputNumber value={fv.timeout_ms || 200} onChange={v => set('timeout_ms', v || 200)} min={50} max={5000} style={{ width: '100%', marginBottom: 12 }} />
        <label style={{ display: 'block', marginBottom: 4, color: COLORS.textSecondary }}>启用</label>
        <Switch checked={fv.enabled !== false} onChange={v => set('enabled', v)} />
      </Modal>
    </div>
  );
}
