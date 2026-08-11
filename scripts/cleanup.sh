#!/bin/bash
# RTA Gateway 日志定时清理脚本
# 建议 crontab: 0 3 * * * /opt/rta-gateway/scripts/cleanup.sh

LOG_DIR="/opt/rta-gateway/logs"
JOURNAL_SIZE="500M"
MAX_LOG_AGE="+7"
DISK_THRESHOLD=85

# 1. 清理应用日志
if [ -d "$LOG_DIR" ]; then
    find "$LOG_DIR" -name "*.log" -mtime $MAX_LOG_AGE -delete 2>/dev/null
fi

# 2. 清理 journal 日志
if command -v journalctl &>/dev/null; then
    journalctl --vacuum-size=$JOURNAL_SIZE 2>/dev/null
fi

# 3. 磁盘空间告警
USED=$(df / | tail -1 | awk '{print $5}' | sed 's/%//')
if [ "$USED" -gt "$DISK_THRESHOLD" ]; then
    echo "WARNING: root disk usage ${USED}% > ${DISK_THRESHOLD}%"
fi
