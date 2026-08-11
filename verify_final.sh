#!/bin/bash
echo "=== Plan 14 with real test OAID MD5 (should bid + products=540269) ==="
curl -s 'https://rta.putup.asia/rta/qianyi/mesu/540269?oad=ccd5c99a-2091-4f81-881d-b0e74511d275&hash_oad=4b3ef6cb72bf3a69f26b3b30bca58bb4&sid=req_test_001&ip=1.1.1.1'
echo ""
