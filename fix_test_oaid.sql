-- 用真实MD5作为test_oaid_map的key
UPDATE delivery_plans
SET test_config = JSON_MERGE_PATCH(
    test_config,
    '{"test_oaid_map": {"4b3ef6cb72bf3a69f26b3b30bca58bb4": "bid"}}'
)
WHERE id = 14;

SELECT id, test_config FROM delivery_plans WHERE id = 14;