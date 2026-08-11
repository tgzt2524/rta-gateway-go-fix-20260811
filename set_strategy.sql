-- 给千易4个计划写入 strategy_id（对应 delivery_fid 的数字部分）
UPDATE delivery_plans
SET test_config = COALESCE(
    JSON_SET(test_config, '$.strategy_id',
        CASE delivery_fid
            WHEN 'mesu/540269' THEN '540269'
            WHEN 'digo/798000' THEN '798000'
            WHEN 'wm/532782' THEN '532782'
            WHEN 'zhsly/249526' THEN '249526'
            ELSE test_config
        END
    ),
    JSON_OBJECT('strategy_id',
        CASE delivery_fid
            WHEN 'mesu/540269' THEN '540269'
            WHEN 'digo/798000' THEN '798000'
            WHEN 'wm/532782' THEN '532782'
            WHEN 'zhsly/249526' THEN '249526'
            ELSE ''
        END
    )
)
WHERE id IN (14,15,16,17);

-- 验证
SELECT id, name, delivery_fid, test_config
FROM delivery_plans WHERE id IN (14,15,16,17);