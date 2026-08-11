-- RTA Gateway v2 数据库初始化
-- 2026-07-30

CREATE DATABASE IF NOT EXISTS rta_gateway CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

USE rta_gateway;

-- ===== 配置表 =====

CREATE TABLE IF NOT EXISTS channels (
    id              INT AUTO_INCREMENT PRIMARY KEY,
    name            VARCHAR(50) NOT NULL,
    display_name    VARCHAR(100),
    protocol        VARCHAR(20) NOT NULL,
    method          VARCHAR(10) DEFAULT 'POST',
    click_param_map JSON,
    callback_params JSON,
    adapter_name    VARCHAR(50),
    enabled         BOOLEAN DEFAULT TRUE,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS customers (
    id              INT AUTO_INCREMENT PRIMARY KEY,
    name            VARCHAR(100) NOT NULL,
    adapter         VARCHAR(50) NOT NULL,
    url             VARCHAR(500),
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS products (
    id              INT AUTO_INCREMENT PRIMARY KEY,
    customer_id     INT NOT NULL,
    name            VARCHAR(100) NOT NULL,
    config          JSON NOT NULL,
    enabled         BOOLEAN DEFAULT TRUE,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (customer_id) REFERENCES customers(id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS delivery_plans (
    id              INT AUTO_INCREMENT PRIMARY KEY,
    product_id      INT NOT NULL,
    channel_id      INT NOT NULL,
    name            VARCHAR(100) NOT NULL,
    delivery_fid    VARCHAR(200),
    rta_path        VARCHAR(200),
    method          VARCHAR(10) DEFAULT 'POST',
    timeout_ms      INT DEFAULT 200,
    test_config     JSON,
    enabled         BOOLEAN DEFAULT TRUE,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (product_id) REFERENCES products(id),
    FOREIGN KEY (channel_id) REFERENCES channels(id)
) ENGINE=InnoDB;

-- ===== 业务明细表 =====

-- 转化记录 (永久, 仅有转化的点击)
CREATE TABLE IF NOT EXISTS conversions (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    click_id        VARCHAR(64) NOT NULL,
    callback_url    TEXT NOT NULL,
    plan_id         INT,
    customer        VARCHAR(50),
    product         VARCHAR(100),
    channel         VARCHAR(50),
    action_type     INT NOT NULL,
    op2             INT,
    cost_price      DECIMAL(10,2),
    qtt_status      INT,
    qtt_response    VARCHAR(500),
    weibo_ip        VARCHAR(50),
    click_time      TIMESTAMP NULL,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_click_id (click_id),
    INDEX idx_created (created_at),
    INDEX idx_action (action_type),
    INDEX idx_plan (plan_id)
) ENGINE=InnoDB;

-- 分钟聚合 (保留30天)
CREATE TABLE IF NOT EXISTS stats_minute (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    minute_time     TIMESTAMP NOT NULL,
    plan_id         INT NOT NULL,
    rta_requests    BIGINT DEFAULT 0,
    bid_yes         BIGINT DEFAULT 0,
    bid_no          BIGINT DEFAULT 0,
    timeouts        BIGINT DEFAULT 0,
    rate_limited    BIGINT DEFAULT 0,
    clicks          BIGINT DEFAULT 0,
    click_ok        BIGINT DEFAULT 0,
    callbacks       BIGINT DEFAULT 0,
    callback_ok     BIGINT DEFAULT 0,
    supplement_pv   BIGINT DEFAULT 0,
    INDEX idx_time_plan (minute_time, plan_id)
) ENGINE=InnoDB;

-- 日聚合 (永久)
CREATE TABLE IF NOT EXISTS daily_stats (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    date            DATE NOT NULL,
    plan_id         INT,
    rta_requests    BIGINT DEFAULT 0,
    bid_yes         BIGINT DEFAULT 0,
    bid_no          BIGINT DEFAULT 0,
    timeouts        BIGINT DEFAULT 0,
    rate_limited    BIGINT DEFAULT 0,
    clicks          BIGINT DEFAULT 0,
    click_ok        BIGINT DEFAULT 0,
    callbacks       BIGINT DEFAULT 0,
    callback_ok     BIGINT DEFAULT 0,
    supplement_pv   BIGINT DEFAULT 0,
    avg_ms          INT DEFAULT 0,
    UNIQUE KEY uk_date_plan (date, plan_id)
) ENGINE=InnoDB;

-- ===== 系统表 =====

CREATE TABLE IF NOT EXISTS users (
    id              INT AUTO_INCREMENT PRIMARY KEY,
    username        VARCHAR(50) NOT NULL UNIQUE,
    password_hash   VARCHAR(255) NOT NULL,
    role            VARCHAR(20) DEFAULT 'admin',
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS operation_logs (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id         INT,
    action          VARCHAR(50),
    target          VARCHAR(200),
    detail          JSON,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_time (created_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS cleanup_logs (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    trigger_level   VARCHAR(20),
    disk_usage      DECIMAL(5,2),
    action_detail   TEXT,
    freed_mb        INT,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_time (created_at)
) ENGINE=InnoDB;

-- ===== 初始数据: 迁移现有 routes.yaml 配置 =====

-- 媒体
INSERT INTO channels (name, display_name, protocol, method, click_param_map, callback_params, adapter_name, enabled) VALUES
('qtt', '趣头条', 'protobuf', 'POST',
 '{"callback_url":"CallbackURL","imei_md5":"IMEIMD5","oaid_md5":"OAIDMD5","idfa_md5":"IDFAMD5","caid":"CAID","android_id_md5":"AndroidIDMD5","os":"OS","os_ver":"OSVer","ip":"IP","ua":"UA","brand":"Brand","model":"Model","language":"Language","ts":"TS"}',
 '["callback_url","action_type","cost_price"]',
 'qtt', TRUE),
('honor', '荣耀', 'json', 'POST',
 '{"requestId":"RequestID","device.oaidMd5":"OAIDMD5","device.imeiMd5":"IMEIMD5","device.ip":"IP","device.ua":"UA","device.osv":"OSVer","device.propagationName":"Model"}',
 '[]',
 'honor', TRUE),
('jicheng', '极乘', 'json', 'GET',
 '{"oaid":"OAID","hash_oaid":"OAIDMD5","imei":"IMEI","hash_imei":"IMEIMD5","ip":"IP","ua":"UA","model":"Model"}',
 '[]',
 'jicheng', FALSE),
('yituo', '易拓', 'get_params', 'GET',
 '{"OAD":"OAID","HASH_OAD":"OAIDMD5","IMEI":"IMEI","HASH_IMEI":"IMEIMD5","IDFA":"IDFA","HASH_IDFA":"IDFAMD5","CAID":"CAID","IP":"IP","UA":"UA","OS_VERSION":"OSVer","MODEL":"Model"}',
 '[]',
 'yituo', FALSE),
('qy', 'qy', 'get_params', 'GET',
 '{"oaid":"OAID","hash_oaid":"OAIDMD5","ip":"IP","ua":"UA","model":"Model"}',
 '[]',
 'qy', FALSE);

-- 广告主
INSERT INTO customers (name, adapter, url) VALUES
('微博', 'weibo', 'https://rta.biz.weibo.com/rtaApi'),
('炫逸', 'xuany', 'http://adrta.vigorousxy.com/rta'),
('yyocpx', 'yyocpx', 'https://sh-rta.yanymobi.com/api/rta');

-- 产品
INSERT INTO products (customer_id, name, config, enabled) VALUES
(1, '爱奇艺安卓', '{"fid":"3506","rta_id":"200034","token":"${WEIBO_TOKEN_200034}","secret":"${WEIBO_SECRET_200034}","delivery_fid":"ytq9zQHy1Sfk","callback_base_url":"https://r.qianyichuanmei.com.cn"}', TRUE),
(1, '哔哩哔哩', '{"fid":"6391","rta_id":"200072","token":"${WEIBO_TOKEN_200072}","delivery_fid":"fm0EOQstqFB","callback_base_url":"https://r.qianyichuanmei.com.cn"}', TRUE),
(1, '红果短剧', '{"fid":"5774","rta_id":"200072","token":"${WEIBO_TOKEN_200072}","callback_base_url":"https://r.qianyichuanmei.com.cn"}', TRUE),
(2, '红果漫剧', '{"pid":12057}', FALSE),
(2, '红果短剧', '{"pid":12385}', FALSE),
(2, '番茄免费小说', '{"pid":12056}', FALSE);

-- 投放计划
INSERT INTO delivery_plans (product_id, channel_id, name, delivery_fid, rta_path, method, timeout_ms, test_config, enabled) VALUES
(1, 1, 'QTT-爱奇艺安卓-计划1', 'ytq9zQHy1Sfk', '/rta/qtt/ytq9zQHy1Sfk', 'POST', 200, '{"test_imei_map":{"0f46a5447c5e07fb06fd53f236622e09":"bid","3da61efe1372e245bf477ab682496323":"nobid","cf08de071c143c737a6c5ce26ca37435":"bid"},"test_oaid_map":{"b39c18c428cb38d5f260853678922e03":"bid","0646a5447c5e074b06fd53f236622e09":"bid"}}', TRUE),
(1, 1, 'QTT-爱奇艺安卓-计划2', NULL, '/rta/qtt/ytq9zQHy1Sfk2', 'POST', 200, NULL, TRUE),
(2, 1, 'QTT-哔哩哔哩', 'fm0EOQstqFB', '/rta/qtt/fm0EOQstqFB', 'POST', 200, '{"test_imei_map":{"0f46a5447c5e07fb06fd53f236622e09":"bid","3da61efe1372e245bf477ab682496323":"nobid","cf08de071c143c737a6c5ce26ca37435":"bid"},"test_oaid_map":{"b39c18c428cb38d5f260853678922e03":"bid","0646a5447c5e074b06fd53f236622e09":"bid"}}', TRUE),
(3, 1, 'QTT-红果短剧', NULL, '/rta/qtt/weibo', 'POST', 200, NULL, TRUE),
(4, 1, 'QTT-红果漫剧', NULL, '/rta/qtt/xy/hongguo', 'GET', 500, '{"test_imei_map":{"0f46a5447c5e07fb06fd53f236622e09":"bid","3da61efe1372e245bf477ab682496323":"nobid","cf08de071c143c737a6c5ce26ca37435":"bid"}}', TRUE),
(5, 1, 'QTT-红果短剧(炫逸)', NULL, '/rta/qtt/xy/p12385', 'GET', 500, '{"test_imei_map":{"0f46a5447c5e07fb06fd53f236622e09":"bid","3da61efe1372e245bf477ab682496323":"nobid"}}', TRUE),
(5, 5, 'qy-红果短剧(炫逸)', NULL, '/rta/qy/xy/p12385', 'GET', 500, '{"test_imei_map":{"0f46a5447c5e07fb06fd53f236622e09":"bid","3da61efe1372e245bf477ab682496323":"nobid"}}', TRUE),
(6, 1, 'QTT-番茄小说', NULL, '/rta/qtt/xy/fanqie', 'GET', 500, '{"test_imei_map":{"0f46a5447c5e07fb06fd53f236622e09":"bid","3da61efe1372e245bf477ab682496323":"nobid","cf08de071c143c737a6c5ce26ca37435":"bid"}}', TRUE);

-- 管理员必须通过 ADMIN_USERNAME/ADMIN_PASSWORD 显式初始化；不在仓库写入默认账号或密码。

-- ===== 创建当日 clicks 表 =====
SET @today = DATE_FORMAT(NOW(), '%Y%m%d');
SET @sql = CONCAT('CREATE TABLE IF NOT EXISTS clicks_', @today, ' (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    click_id        VARCHAR(64) NOT NULL,
    plan_id         INT NOT NULL,
    callback_url    TEXT,
    device_id       VARCHAR(64),
    req_id          VARCHAR(128),
    matched         BOOLEAN DEFAULT FALSE,
    weibo_status    INT,
    weibo_ms        INT,
    client_ip       VARCHAR(50),
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_click_id (click_id),
    INDEX idx_created (created_at),
    INDEX idx_plan (plan_id)
) ENGINE=InnoDB');
PREPARE stmt FROM @sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
