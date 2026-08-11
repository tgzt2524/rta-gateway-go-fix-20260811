#!/bin/bash
echo "=== Plan 14 with test OAID (should bid + strategy_id) ==="
curl -s 'https://rta.putup.asia/rta/qianyi/mesu/540269?oad=ccd5c99a-2091-4f81-881d-b0e74511d275&hash_oad=ccd5c99a2091-4f81-881d-b0e74511d275&sid=req_test&ip=1.1.1.1'
echo ""
echo "=== Plan 15 without test OAID (should not bid) ==="
curl -s 'https://rta.putup.asia/rta/qianyi/digo/798000?oad=test123&hash_oad=abc123&sid=req_test&ip=1.1.1.1'
echo ""
