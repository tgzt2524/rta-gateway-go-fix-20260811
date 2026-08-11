# RTA Gateway 单机部署方案

## 1. 系统要求

- OS: Linux (CentOS 7+ / Ubuntu 20.04+)
- CPU: 4核+（RTA 延迟敏感，建议独享）
- 内存: 4GB+
- Go: 不需要（二进制已静态编译）

## 2. 部署文件

```bash
# 创建部署目录
mkdir -p /opt/rta-gateway/{bin,configs,logs}

# 上传文件
#   bin/rta-gateway     →  /opt/rta-gateway/bin/rta-gateway
#   configs/routes.yaml  →  /opt/rta-gateway/configs/routes.yaml

chmod +x /opt/rta-gateway/bin/rta-gateway
```

## 3. 配置文件

`/opt/rta-gateway/configs/routes.yaml`:

```yaml
routes:
  - name: "荣耀-到-微博"
    channel_path: "/rta/honor"
    channel_adapter: "honor"
    customer_adapter: "weibo"
    customer_url: "https://rta.biz.weibo.com/rtaApi"
    timeout_ms: 80
    method: POST

global:
  max_connections: 500
  max_connections_per_host: 100
  keepalive_timeout: 30
  fallback_status_code: 204

customers:
  weibo:
    rta_id: "200072"
    token: "${WEIBO_TOKEN_200072}"
```

## 4. Systemd 服务

`/etc/systemd/system/rta-gateway.service`:

```ini
[Unit]
Description=RTA Gateway
After=network.target

[Service]
Type=simple
User=nobody
WorkingDirectory=/opt/rta-gateway
ExecStart=/opt/rta-gateway/bin/rta-gateway \
    -config /opt/rta-gateway/configs/routes.yaml \
    -addr :8080
Restart=always
RestartSec=5
LimitNOFILE=65535

# 日志
StandardOutput=append:/opt/rta-gateway/logs/stdout.log
StandardError=append:/opt/rta-gateway/logs/stderr.log

[Install]
WantedBy=multi-user.target
```

```bash
systemctl daemon-reload
systemctl enable rta-gateway
systemctl start rta-gateway
systemctl status rta-gateway
```

Before starting the service, provide `JWT_SECRET` (at least 32 characters),
`ADMIN_PASSWORD` for first-time administrator creation, and the route/database
secrets such as `WEIBO_TOKEN_200072`, `WEIBO_TOKEN_200034`,
`WEIBO_SECRET_200034`, and `MYSQL_DSN` through the service environment or a
protected environment file. The gateway does not contain default credentials.

## 5. Nginx 反向代理（HTTPS）

`/etc/nginx/conf.d/rta-gateway.conf`:

```nginx
upstream rta_backend {
    server 127.0.0.1:8080;
    keepalive 100;
}

server {
    listen 443 ssl http2;
    server_name rta.your-domain.com;

    ssl_certificate     /etc/ssl/certs/your-cert.pem;
    ssl_certificate_key /etc/ssl/private/your-key.pem;

    # RTA 延迟敏感，关闭不必要的功能
    ssl_session_cache   shared:SSL:10m;
    ssl_session_timeout 10m;

    location / {
        proxy_pass http://rta_backend;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;

        # 超时设置（毫秒级业务）
        proxy_connect_timeout 100ms;
        proxy_read_timeout 200ms;
        proxy_send_timeout 100ms;
    }

    location /health {
        proxy_pass http://rta_backend;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
    }
}
```

```bash
nginx -t && systemctl reload nginx
```

## 6. 验证

```bash
# 健康检查
curl -s https://rta.your-domain.com/health
# {"status":"ok","version":"go-1.0","routes":1}

# 模拟荣耀请求
curl -s -X POST https://rta.your-domain.com/rta/honor \
  -H "Content-Type: application/json" \
  -d '{
    "requestId": "test-001",
    "requestTime": 1717000000000,
    "rtaIdList": ["rta_001"],
    "device": {
        "ua": "Mozilla/5.0",
        "ip": "1.2.3.4",
        "propagationName": "Magic 4 Pro",
        "os": "android",
        "osv": "13",
        "oaid": "test-oaid",
        "oaidMd5": "2e32a08025f0665d68f02dce5daae08d"
    }
}'
# 预期返回: {"code":0,"message":"ok","interested":"Y",...}

# 不投放测试（用不投放设备号）
curl -s -X POST https://rta.your-domain.com/rta/honor \
  -H "Content-Type: application/json" \
  -d '{
    "requestId": "test-002",
    "requestTime": 1717000000000,
    "rtaIdList": ["rta_001"],
    "device": {
        "ua": "Mozilla/5.0",
        "ip": "1.2.3.4",
        "propagationName": "Magic 4 Pro",
        "os": "android",
        "osv": "13",
        "oaidMd5": "6666c9c9fa63216652adf9f2689774bd"
    }
}'
# 预期返回: {"code":0,"message":"ok","interested":"N"}
```

## 7. 文件清单

```
/opt/rta-gateway/
├── bin/
│   └── rta-gateway          # 二进制 (8.9M)
├── configs/
│   └── routes.yaml           # 路由配置
└── logs/
    ├── stdout.log
    └── stderr.log
```

## 8. 常用运维命令

```bash
# 启停
systemctl start rta-gateway
systemctl stop rta-gateway
systemctl restart rta-gateway

# 查看日志
tail -f /opt/rta-gateway/logs/stdout.log
journalctl -u rta-gateway -f

# 查看连接数
ss -antp | grep 8080 | wc -l
```
