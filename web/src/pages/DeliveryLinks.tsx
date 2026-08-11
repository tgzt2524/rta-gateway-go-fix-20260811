import { useState, useMemo } from 'react';
import { Table, Button, Dropdown, Typography, Space, Tag, Input, App } from 'antd';
import type { MenuProps } from 'antd';
import { CopyOutlined, SearchOutlined, DownOutlined } from '@ant-design/icons';
import { useApi } from '../api/hooks';
import type { Customer } from '../api/types';
import { COLORS, pageTitleStyle } from '../theme';

const DOMAIN = 'https://rta.putup.asia';

// 各媒体点击监测URL宏参数模板
// key = channel.name, 宏用 __XXX__ 格式，媒体后台会替换为真实值
const CLICK_MACROS: Record<string, string> = {
  qtt: 'oaid_md5=__OAIDMD5__&oaid=__OAID__&imei_md5=__IMEIMD5__&idfa_md5=__IDFAMD5__&android_id_md5=__ANDROIDIDMD5__&callback_url=__CALLBACK_URL__&ip=__IP__&ua=__UA__&brand=__BRAND__&model=__MODEL__&os=__OS__&os_ver=__OS_VER__&ts=__TS__&caid=__CAID__',
  qianyi: 'oad=__OAD__&hash_oad=__HASH_OAD__&sid=__SID__&hash_imei=__HASH_IMEI__&imei=__IMEI__&idfa=__IDFA__&idfa_md5=__IDFA_MD5__&androidid=__ANDROIDID__&ip=__IP__&ua=__UA__&model=__MODEL__&os=__OS__&os_version=__OS_VERSION__&caid=__CAID__&callback_url=__CALLBACK_URL__',
  honor: 'ip=__IP__&ua=__UA__&requestId=__RequestID__&device.imeiMd5=__IMEIMD5__&device.oaidMd5=__OAIDMD5__&device.osv=__OSVer__&device.propagationName=__Model__&callback_url=__CALLBACK_URL__',
};

function buildClickUrl(domain: string, chName: string, fid: string): string {
  const macros = CLICK_MACROS[chName] || CLICK_MACROS.qtt;
  return `${domain}/click/${chName}/${fid}?${macros}`;
}

interface LinkRow {
  key: string;
  planId: number;
  planName: string;
  customerName: string;
  adapter: string;
  productName: string;
  channelName: string;
  rtaPath: string;
  deliveryFid: string;
  rtaUrl: string;
  clickUrl: string;
  callbackUrl: string;
}

export default function DeliveryLinks() {
  const { message } = App.useApp();
  const [search, setSearch] = useState('');

  const { data: plansTree = [], isLoading } = useApi<Customer[]>(['plans-links'], '/plans');

  const rows = useMemo<LinkRow[]>(() => {
    return (plansTree || []).flatMap(c =>
      (c.products || []).flatMap(p =>
        (p.plans || []).map(pl => {
          const adapter = c.adapter || 'weibo';
          const chName = pl.channel_name || 'qtt';
          const fid = pl.delivery_fid || String(pl.id);
          return {
            key: `link-${pl.id}`,
            planId: pl.id,
            planName: pl.name,
            customerName: c.name,
            adapter,
            productName: p.name,
            channelName: chName,
            rtaPath: pl.rta_path || `/rta/${chName}/${fid}`,
            deliveryFid: fid,
            rtaUrl: `${DOMAIN}${pl.rta_path || ''}`,
            clickUrl: buildClickUrl(DOMAIN, chName, fid),
            callbackUrl: `${DOMAIN}/callback/${adapter}/{click_id}`,
          };
        })
      )
    );
  }, [plansTree]);

  const adapterFilters = useMemo(() => {
    const set = new Set(rows.map(r => r.adapter));
    return Array.from(set).map(a => ({ text: a, value: a }));
  }, [rows]);
  const filtered = rows.filter(r => {
    if (!search) return true;
    const s = search.toLowerCase();
    return r.planName.toLowerCase().includes(s) || r.customerName.toLowerCase().includes(s) || r.productName.toLowerCase().includes(s) || r.rtaPath.toLowerCase().includes(s);
  });

  const copy = (text: string) => {
    if (navigator.clipboard) {
      navigator.clipboard.writeText(text).then(() => message.success('已复制')).catch(() => fallbackCopy(text));
    } else {
      fallbackCopy(text);
    }
  };
  const fallbackCopy = (text: string) => {
    const ta = document.createElement('textarea');
    ta.value = text; ta.style.position = 'fixed'; ta.style.opacity = '0';
    document.body.appendChild(ta); ta.select();
    try { document.execCommand('copy'); message.success('已复制'); }
    catch { message.error('复制失败，请手动复制'); }
    document.body.removeChild(ta);
  };

  const linkMenuItems = (row: LinkRow): MenuProps['items'] => [
    { key: 'rta', label: 'RTA 链接', onClick: () => copy(row.rtaUrl) },
    { key: 'click', label: '点击监测链接', onClick: () => copy(row.clickUrl) },
    { key: 'callback', label: '回调链接', onClick: () => copy(row.callbackUrl) },
  ];

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 16 }}>
        <Typography.Title level={4} style={{ ...pageTitleStyle, margin: 0 }}>投放链接管理</Typography.Title>
        <Input placeholder="搜索计划/广告主/产品..." prefix={<SearchOutlined />} value={search} onChange={e => setSearch(e.target.value)} style={{ width: 280 }} allowClear />
      </div>
      <Table<LinkRow>
        dataSource={filtered}
        rowKey="key"
        loading={isLoading}
        size="small"
        scroll={{ x: 800 }}
        pagination={{ pageSize: 50, showSizeChanger: true, showTotal: t => `共 ${t} 条` }}
        columns={[
          { title: '广告主', dataIndex: 'customerName', key: 'customerName', width: 100 },
          { title: '产品', dataIndex: 'productName', key: 'productName', width: 120 },
          { title: '投放计划', dataIndex: 'planName', key: 'planName', width: 160 },
          {
            title: '适配器', dataIndex: 'adapter', key: 'adapter', width: 100,
            filters: adapterFilters,
            onFilter: (v, r) => r.adapter === v,
            render: (v: string) => <Tag color="blue">{v}</Tag>,
          },
          { title: '媒体', dataIndex: 'channelName', key: 'channelName', width: 80, render: (v: string) => <Tag>{v}</Tag> },
          {
            title: 'RTA路径', dataIndex: 'rtaPath', key: 'rtaPath', width: 200, ellipsis: true,
            render: (v: string) => <Typography.Text style={{ color: COLORS.primary, fontSize: 12 }}>{v}</Typography.Text>,
          },
          {
            title: '链接', key: 'links', width: 130,
            render: (_, row) => (
              <Dropdown menu={{ items: linkMenuItems(row) }}>
                <Button type="primary" size="small" ghost icon={<CopyOutlined />}>
                  复制链接 <DownOutlined />
                </Button>
              </Dropdown>
            ),
          },
        ]}
      />
    </div>
  );
}
