#!/usr/bin/env python3
with open('/home/dministrator/rta-gateway-go/configs/routes.yaml', 'r') as f:
    content = f.read()

marker = '# 趣头条 → 炫逸（红果短剧，pid=12385）'
idx = content.find(marker)
assert idx > 0, 'Marker not found'

new_route = '''  # qy → 炫逸（红果短剧，pid=12385）
  - name: "qy-炫逸(红果短剧)"
    channel_path: "/rta/qy/xy/p12385"
    channel_adapter: "qy"
    customer_adapter: "xy"
    customer_url: "http://adrta.vigorousxy.com/rta"
    customer_config:
      pid: 12385
      test_imei_map:
        "0f46a5447c5e07fb06fd53f236622e09": "bid"
        "3da61efe1372e245bf477ab682496323": "nobid"
    timeout_ms: 500
    debug: false
    method: "GET"

'''

content = content[:idx] + new_route + content[idx:]
with open('/home/dministrator/rta-gateway-go/configs/routes.yaml', 'w') as f:
    f.write(content)
print('OK')
