-- 千易渠道配置和流量检查
SELECT dp.id, dp.name, ch.click_param_map, ch.callback_params
FROM delivery_plans dp JOIN channels ch ON dp.channel_id=ch.id
WHERE ch.name='qianyi' LIMIT 1;

-- 今天千易流量
SELECT plan_id, SUM(rta_requests) as rta, SUM(bid_yes) as bid, SUM(clicks) as clicks
FROM stats_minute WHERE DATE(minute_time)=CURDATE() AND plan_id IN (14,15,16,17)
GROUP BY plan_id;
