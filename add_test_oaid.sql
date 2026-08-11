-- 给计划14加联调测试设备(强制bid)，验证 products 返回 strategy_id
UPDATE delivery_plans
SET test_config = JSON_MERGE_PATCH(
    test_config,
    '{"test_oaid_map": {"ccd5c99a-2091-4f81-881d-b0e74511d275": "bid"}}'
)
WHERE id = 14;

SELECT id, name, test_config FROM delivery_plans WHERE id = 14;