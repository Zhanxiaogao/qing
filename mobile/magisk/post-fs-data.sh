#!/system/bin/sh
MODDIR=${0%/*}
. "$MODDIR/bin/lib.sh"

cert_dir_init || exit 1
sync_mod_system_dir >/dev/null 2>&1 || true

if [ "$(cert_count)" -gt 0 ] && overlay_lock; then
    if [ "$(get_api)" -ge 34 ] && [ -d "$APEX_CACERTS" ]; then
        mount_target_early "$APEX_CACERTS" || log "早期 APEX 挂载未完成，交由 service.sh 补挂"
    fi
    if [ -d "$SYSTEM_CACERTS" ]; then
        mount_target_early "$SYSTEM_CACERTS" || log "早期 /system 挂载未完成，交由 service.sh 补挂"
    fi
fi
overlay_unlock
