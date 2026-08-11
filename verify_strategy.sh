#!/bin/bash
echo "=== Plan 14 (mesu/540269) ==="
curl -s 'https://rta.putup.asia/rta/qianyi/mesu/540269?oad=test123&hash_oad=abc123&sid=req_test&ip=1.1.1.1'
echo ""
echo "=== Plan 15 (digo/798000) ==="
curl -s 'https://rta.putup.asia/rta/qianyi/digo/798000?oad=test123&hash_oad=abc123&sid=req_test&ip=1.1.1.1'
echo ""
echo "=== Plan 16 (wm/532782) ==="
curl -s 'https://rta.putup.asia/rta/qianyi/wm/532782?oad=test123&hash_oad=abc123&sid=req_test&ip=1.1.1.1'
echo ""
echo "=== Plan 17 (zhsly/249526) ==="
curl -s 'https://rta.putup.asia/rta/qianyi/zhsly/249526?oad=test123&hash_oad=abc123&sid=req_test&ip=1.1.1.1'
echo ""
echo "=== Health check ==="
curl -s 'https://rta.putup.asia/api/system/health'
echo ""
