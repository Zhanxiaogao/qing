#!/system/bin/sh
MODDIR=${0%/*}
. "$MODDIR/bin/lib.sh"

rm -rf "$MODDIR/system" 2>/dev/null || true
echo "卸载后的首次重启会清除本次开机的证书挂载。"
log "已请求卸载；本次开机的证书挂载由重启清除。持久化证书数据保留在 $MOD_CERTS。"
