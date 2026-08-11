#!/bin/bash
echo "=== 1. Health check ==="
curl -s 'https://rta.putup.asia/api/system/health'
echo ""
echo "=== 2. 正常RTA(非联调设备,should not bid,no products) ==="
curl -s 'https://rta.putup.asia/rta/qianyi/mesu/540269?oad=normaltest&hash_oad=abcd1234&sid=req_norm&ip=1.1.1.1'
echo ""
echo "=== 3. 4个计划均不返回联调products ==="
for p in mesu/540269 digo/798000 wm/532782 zhsly/249526; do
  curl -s "https://rta.putup.asia/rta/qianyi/$p?oad=normaltest&hash_oad=abcd1234&sid=req_n&ip=1.1.1.1"
  echo ""
done
echo "=== 4. 回调链路 ==="
curl -s 'https://rta.putup.asia/callback/zhijie/test_click?conv_action=android_activate'
echo ""
echo "=== 5. 服务状态 ==="
systemctl is-active rta-gateway