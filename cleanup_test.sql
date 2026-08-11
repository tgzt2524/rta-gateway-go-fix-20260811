-- 清理计划14的联调测试设备，只保留 strategy_id
UPDATE delivery_plans
SET test_config = JSON_REMOVE(test_config, '$.test_oaid_map')
WHERE id = 14;

SELECT id, name, delivery_fid, test_config
FROM delivery_plans WHERE id IN (14,15,16,17);