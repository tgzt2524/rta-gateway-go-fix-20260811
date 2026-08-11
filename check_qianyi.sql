SELECT dp.id, dp.name, dp.rta_path, dp.method, dp.timeout_ms, dp.enabled, dp.delivery_fid,
       c.name as customer, c.adapter, c.url as customer_url,
       p.name as product, p.config as product_config,
       ch.display_name as channel, ch.name as channel_name
FROM delivery_plans dp
JOIN products p ON dp.product_id=p.id
JOIN customers c ON p.customer_id=c.id
JOIN channels ch ON dp.channel_id=ch.id
WHERE ch.name LIKE '%qianyi%' OR ch.display_name LIKE '%千易%'
ORDER BY dp.id;
