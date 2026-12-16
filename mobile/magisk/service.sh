#!/system/bin/sh
MODDIR=${0%/*}
. "$MODDIR/bin/lib.sh"

i=0
while [ "$(getprop sys.boot_completed 2>/dev/null)" != "1" ] && [ "$i" -lt 120 ]; do
    sleep 1
    i=$((i + 1))
done

log "开机只读核验开始（等待 ${i}s）"
[ "$(cert_count)" -gt 0 ] || { log "无模块证书，跳过"; exit 0; }

if targets_ready_readonly; then
    log "开机只读核验通过：所有关键命名空间已就绪，无需额外操作"
    exit 0
fi

log "只读核验发现缺失命名空间，执行补挂"
rc=0
mode=$(apply_all_targets all) || rc=$?
log "开机补挂完成：mode=$mode rc=$rc"
exit "$rc"
