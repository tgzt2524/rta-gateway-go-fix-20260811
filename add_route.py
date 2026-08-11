#!/usr/bin/env python3
with open('/home/dministrator/rta-gateway-go/configs/routes.yaml', 'r') as f:
    content = f.read()

marker = '# 趣头条 → 炫逸（红果漫剧，pid=12057）'
idx = content.find(marker)
assert idx > 0, 'Marker not found'

new_route = '''  # 趣头条 → 炫逸（新产品，pid=12385）
  - name: "趣头条-炫逸(新产品)"
    channel_path: "/rta/qtt/xy/p12385"
    channel_adapter: "qtt"
    customer_adapter: "xy"
    customer_url: "http://adrta.vigorousxy.com/rta"
    customer_config:
      pid: 12385
      test_imei_map:
        "0f46a5447c5e07fb06fd53f236622e09": "bid"
        "3da61efe1372e245bf477ab682496323": "nobid"
        "cf08de071c143c737a6c5ce26ca37435": "bid"
    timeout_ms: 500
    debug: false
    method: "GET"

'''

content = content[:idx] + new_route + content[idx:]
with open('/home/dministrator/rta-gateway-go/configs/routes.yaml', 'w') as f:
    f.write(content)
print('OK - route added')
