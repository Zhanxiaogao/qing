#!/system/bin/sh

DATA_DIR="${QING_DATA_DIR:-/data/adb/cacerts-store}"
MOD_CERTS="$DATA_DIR/certs"
STATE_DIR="$DATA_DIR/state"
LOG_FILE="$STATE_DIR/module.log"

APEX_CACERTS="${QING_APEX_CACERTS:-/apex/com.android.conscrypt/cacerts}"
SYSTEM_CACERTS="${QING_SYSTEM_CACERTS:-/system/etc/security/cacerts}"
MOD_SYS_CACERTS="$MODDIR/system/etc/security/cacerts"
PLACEHOLDER_CERT="$MODDIR/bin/slot-placeholder.pem"

BB=""
for candidate in /data/adb/magisk/busybox /data/adb/ksu/bin/busybox /data/adb/ap/bin/busybox; do
    [ -x "$candidate" ] && BB="$candidate" && break
done
[ -n "$BB" ] || BB=$(command -v busybox 2>/dev/null) || true

log() {
    mkdir -p "$STATE_DIR" 2>/dev/null || return 1
    printf '[%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$*" >> "$LOG_FILE"
}

log_rotate() {
    local bytes
    [ -f "$LOG_FILE" ] || return 0
    bytes=$(wc -c < "$LOG_FILE" 2>/dev/null | tr -d ' ')
    [ -n "$bytes" ] || return 0
    [ "$bytes" -gt 131072 ] || return 0
    tail -c 98304 "$LOG_FILE" > "$LOG_FILE.new" && mv -f "$LOG_FILE.new" "$LOG_FILE"
}

get_api() {
    local api
    api=$(getprop ro.build.version.sdk 2>/dev/null)
    echo "${api:-0}"
}

detect_root() {
    if [ -n "${KSU:-}" ] || [ -d /data/adb/ksu ]; then
        echo "KernelSU / SukiSU ${KSU_VER:-}"
    elif [ -n "${APATCH:-}" ] || [ -d /data/adb/ap ]; then
        echo "APatch ${APATCH_VER:-}"
    elif [ -n "${MAGISK_VER:-}" ] || [ -d /data/adb/magisk ]; then
        echo "Magisk ${MAGISK_VER:-}"
    else
        echo "Unknown"
    fi
}

module_state() {
    if [ -f "$MODDIR/disable" ]; then echo disabled; return; fi
    if [ -f "$MODDIR/remove" ]; then echo removing; return; fi
    echo active
}

valid_cert_name() {
    case "$1" in
        [0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f].[0-9]|\
        [0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f].[0-9][0-9]) return 0 ;;
    esac
    return 1
}

is_pem_cert() {
    local file="$1"
    [ -f "$file" ] || return 1
    head -c 64 "$file" 2>/dev/null | grep -q -- '-----BEGIN CERTIFICATE-----'
}

cert_dir_init() {
    mkdir -p "$MOD_CERTS" "$STATE_DIR" || return 1
    [ -f "$STATE_DIR/.migrated" ] && return 0
    local file name dir
    for dir in certs state; do
        [ -d "$MODDIR/$dir" ] || continue
        for file in "$MODDIR/$dir"/*; do
            [ -f "$file" ] || continue
            name=${file##*/}
            [ -e "$DATA_DIR/$dir/$name" ] || cp -p "$file" "$DATA_DIR/$dir/$name" || return 1
        done
    done
    : > "$STATE_DIR/.migrated"
}

cert_list() {
    local file
    for file in "$MOD_CERTS"/*; do
        [ -f "$file" ] && valid_cert_name "${file##*/}" && is_pem_cert "$file" && printf '%s\n' "$file"
    done
    return 0
}

cert_count() {
    local file count=0
    for file in $(cert_list); do count=$((count + 1)); done
    echo "$count"
}

count_certs_in() {
    local file count=0
    [ -d "$1" ] || { echo 0; return 0; }
    for file in "$1"/*; do
        [ -f "$file" ] && count=$((count + 1))
    done
    echo "$count"
}

target_dirs() {
    if [ "$(get_api)" -ge 34 ] && [ -d "$APEX_CACERTS" ]; then
        echo "$APEX_CACERTS"
    fi
    [ -d "$SYSTEM_CACERTS" ] && echo "$SYSTEM_CACERTS"
    return 0
}

target_dir() {
    if [ "$(get_api)" -ge 34 ] && [ -d "$APEX_CACERTS" ]; then
        echo "$APEX_CACERTS"
    else
        echo "$SYSTEM_CACERTS"
    fi
}

target_kind() {
    case "$1" in
        "$APEX_CACERTS") echo "apex" ;;
        "$SYSTEM_CACERTS") echo "system" ;;
        *) echo "other" ;;
    esac
}

find_nsenter() {
    if [ -x /system/bin/nsenter ]; then
        echo /system/bin/nsenter
    elif [ -n "$BB" ] && "$BB" nsenter --help >/dev/null 2>&1; then
        echo "$BB nsenter"
    else
        return 1
    fi
}

# Compare certificate bytes within all slots for the same subject hash.
certificate_in_dir() {
    local file="$1" dir="$2" name hash candidate
    [ -d "$dir" ] || return 1
    name=${file##*/}
    hash=${name%%.*}
    for candidate in "$dir/$hash".*; do
        [ -f "$candidate" ] && cmp -s "$file" "$candidate" && return 0
    done
    return 1
}

all_certs_in_dir() {
    local dir="$1" file
    [ -d "$dir" ] || return 1
    for file in $(cert_list); do
        certificate_in_dir "$file" "$dir" || return 1
    done
    return 0
}

add_stage_cert() {
    local file="$1" dest="$2" name hash slot=0
    is_pem_cert "$file" || return 1
    certificate_in_dir "$file" "$dest" && return 0
    name=${file##*/}
    hash=${name%%.*}
    while [ "$slot" -lt 100 ]; do
        if [ ! -e "$dest/$hash.$slot" ]; then
            cp "$file" "$dest/$hash.$slot"
            return $?
        fi
        slot=$((slot + 1))
    done
    return 1
}

is_placeholder_cert() {
    [ -f "$PLACEHOLDER_CERT" ] && [ -f "$1" ] && cmp -s "$1" "$PLACEHOLDER_CERT" 2>/dev/null
}

use_apex_slot_offset() {
    [ "$(get_api)" -ge 34 ] && [ -d "$APEX_CACERTS" ] && [ -d "$SYSTEM_CACERTS" ] && [ -f "$PLACEHOLDER_CERT" ]
}

stage_certs_for_target() {
    local target="$1" dest="$2" file name hash hashes="" h k slot placed
    if [ "$target" = "$APEX_CACERTS" ] && use_apex_slot_offset; then
        for file in $(cert_list); do
            name=${file##*/}
            hash=${name%%.*}
            case " $hashes " in
                *" $hash "*) ;;
                *) hashes="$hashes $hash" ;;
            esac
        done
        for h in $hashes; do
            k=0
            for file in $(cert_list); do
                name=${file##*/}
                [ "${name%%.*}" = "$h" ] && k=$((k + 1))
            done
            slot=0
            placed=0
            while [ "$placed" -lt "$k" ] && [ "$slot" -lt 100 ]; do
                if [ ! -e "$dest/$h.$slot" ]; then
                    cp "$PLACEHOLDER_CERT" "$dest/$h.$slot" || return 1
                    placed=$((placed + 1))
                fi
                slot=$((slot + 1))
            done
            [ "$placed" -eq "$k" ] || return 1
            for file in $(cert_list); do
                name=${file##*/}
                if [ "${name%%.*}" = "$h" ]; then
                    add_stage_cert "$file" "$dest" || return 1
                fi
            done
        done
        return 0
    fi

    for file in $(cert_list); do
        add_stage_cert "$file" "$dest" || return 1
    done
    return 0
}

set_context() {
    local ref="$1" dest="$2" default_ctx ctx=""
    [ "$(getenforce 2>/dev/null)" = "Enforcing" ] || return 0
    case "$ref" in
        "$APEX_CACERTS") default_ctx="u:object_r:system_security_cacerts_file:s0" ;;
        *) default_ctx="u:object_r:system_file:s0" ;;
    esac
    if [ -e "$ref" ]; then
        ctx=$(ls -Zd "$ref" 2>/dev/null | awk '{print $1}')
    fi
    if [ -n "$ctx" ] && [ "$ctx" != "?" ]; then
        chcon -R "$ctx" "$dest" 2>/dev/null || chcon -R "$default_ctx" "$dest" 2>/dev/null
    else
        chcon -R "$default_ctx" "$dest" 2>/dev/null
    fi
}

sync_mod_system_dir() {
    local file name
    [ -n "$MODDIR" ] || return 1
    if [ "$(get_api)" -ge 34 ] && [ -d "$APEX_CACERTS" ]; then
        rm -rf "$MODDIR/system" 2>/dev/null || true
        return 0
    fi
    mkdir -p "$MOD_SYS_CACERTS" || return 1
    for file in "$MOD_SYS_CACERTS"/*; do
        [ -f "$file" ] && rm -f "$file"
    done
    for file in $(cert_list); do
        name=${file##*/}
        cp -f "$file" "$MOD_SYS_CACERTS/$name" || return 1
    done
    chown -R 0:0 "$MOD_SYS_CACERTS" 2>/dev/null || true
    chmod 0755 "$MOD_SYS_CACERTS" 2>/dev/null || true
    chmod 0644 "$MOD_SYS_CACERTS"/* 2>/dev/null || true
    set_context "$SYSTEM_CACERTS" "$MOD_SYS_CACERTS" || true
    return 0
}

is_tmpfs_mounted_on() {
    local target="$1" mountinfo="${2:-/proc/self/mountinfo}"
    [ -r "$mountinfo" ] || return 1
    awk -v tgt="$target" '
        {
            fs = ""
            for (i = 7; i < NF; i++) {
                if ($i == "-") { fs = $(i + 1); break }
            }
            if ($5 == tgt) last = fs
        }
        END { exit (last == "tmpfs" ? 0 : 1) }
    ' "$mountinfo"
}

boot_id_now() {
    if [ -r /proc/sys/kernel/random/boot_id ]; then
        cat /proc/sys/kernel/random/boot_id 2>/dev/null
    else
        echo "unknown"
    fi
}

baseline_file_for() {
    echo "$STATE_DIR/baseline.$(target_kind "$1").list"
}

ensure_boot_session() {
    local cur prev=""
    mkdir -p "$STATE_DIR" || return 1
    cur=$(boot_id_now)
    [ -f "$STATE_DIR/boot_id" ] && prev=$(cat "$STATE_DIR/boot_id" 2>/dev/null)
    if [ "$cur" != "$prev" ]; then
        rm -f "$STATE_DIR"/baseline.*.list
        printf '%s\n' "$cur" > "$STATE_DIR/boot_id"
    fi
}

record_baseline() {
    local target="$1" src_dir="$2" bfile file name modf is_mod
    ensure_boot_session || return 1
    bfile=$(baseline_file_for "$target")
    [ -s "$bfile" ] && return 0
    : > "$bfile.tmp" || return 1
    for file in "$src_dir"/*; do
        [ -f "$file" ] || continue
        is_placeholder_cert "$file" && continue
        name=${file##*/}
        is_mod=0
        for modf in $(cert_list); do
            if cmp -s "$file" "$modf" 2>/dev/null; then
                is_mod=1
                break
            fi
        done
        [ "$is_mod" -eq 0 ] && printf '%s\n' "$name" >> "$bfile.tmp"
    done
    mv -f "$bfile.tmp" "$bfile"
}

find_stock_cacerts_dir() {
    local target="$1" cand n
    if [ "$target" = "$APEX_CACERTS" ]; then
        for cand in /apex/com.android.conscrypt@*/cacerts; do
            [ -d "$cand" ] || continue
            n=$(count_certs_in "$cand")
            if [ "$n" -ge 10 ]; then
                echo "$cand"
                return 0
            fi
        done
        if [ -d "$APEX_CACERTS" ] && ! is_tmpfs_mounted_on "$APEX_CACERTS"; then
            n=$(count_certs_in "$APEX_CACERTS")
            if [ "$n" -ge 10 ]; then
                echo "$APEX_CACERTS"
                return 0
            fi
        fi
        if [ -d "$SYSTEM_CACERTS" ] && ! is_tmpfs_mounted_on "$SYSTEM_CACERTS"; then
            n=$(count_certs_in "$SYSTEM_CACERTS")
            if [ "$n" -ge 10 ]; then
                echo "$SYSTEM_CACERTS"
                return 0
            fi
        fi
        return 1
    fi

    if [ -d "$SYSTEM_CACERTS" ] && ! is_tmpfs_mounted_on "$SYSTEM_CACERTS"; then
        n=$(count_certs_in "$SYSTEM_CACERTS")
        if [ "$n" -ge 10 ]; then
            echo "$SYSTEM_CACERTS"
            return 0
        fi
    fi
    for cand in /apex/com.android.conscrypt@*/cacerts; do
        [ -d "$cand" ] || continue
        n=$(count_certs_in "$cand")
        if [ "$n" -ge 10 ]; then
            echo "$cand"
            return 0
        fi
    done
    if [ -d "$SYSTEM_CACERTS" ]; then
        n=$(count_certs_in "$SYSTEM_CACERTS")
        if [ "$n" -ge 10 ]; then
            echo "$SYSTEM_CACERTS"
            return 0
        fi
    fi
    return 1
}

collect_critical_pids() {
    local p name
    echo 1
    for name in zygote zygote64 webview_zygote usap32 usap64 system_server; do
        for p in $(pidof "$name" 2>/dev/null); do
            echo "$p"
        done
    done
    if /system/bin/ps -A -o PID,NAME >/dev/null 2>&1; then
        /system/bin/ps -A -o PID,NAME 2>/dev/null | awk '
            $1 ~ /^[0-9]+$/ && ($2 ~ /zygote/ || $2 ~ /usap/) { print $1 }
        '
    else
        ps -ef 2>/dev/null | awk '
            $2 ~ /^[0-9]+$/ && ($0 ~ /zygote/ || $0 ~ /usap/) { print $2 }
        '
    fi
}

collect_app_pids() {
    if /system/bin/ps -A -o PID,UID >/dev/null 2>&1; then
        /system/bin/ps -A -o PID,UID 2>/dev/null | awk '
            $1 ~ /^[0-9]+$/ && $2 ~ /^[0-9]+$/ && $2 >= 10000 { print $1 }
        '
    fi
}

dedup_pids_by_ns() {
    local pid ns seen=" "
    for pid in "$@"; do
        case "$pid" in ''|*[!0-9]*) continue ;; esac
        [ -e "/proc/$pid/ns/mnt" ] || continue
        ns=$(readlink "/proc/$pid/ns/mnt" 2>/dev/null) || ns=""
        case "$ns" in
            mnt:\[*\])
                case "$seen" in
                    *" $ns "*) continue ;;
                esac
                seen="$seen$ns "
                ;;
        esac
        echo "$pid"
    done
}

ns_needs_sync() {
    local pid="$1" target="$2" expect_mode="${3:-all}" bfile
    local dir="/proc/$pid/root$target"
    [ -d "$dir" ] || return 0
    if ! all_certs_in_dir "$dir"; then
        return 0
    fi
    if [ "$expect_mode" = "strict" ]; then
        bfile=$(baseline_file_for "$target")
        if [ -s "$bfile" ]; then
            local f name
            for f in "$dir"/*; do
                [ -f "$f" ] || continue
                is_placeholder_cert "$f" && continue
                name=${f##*/}
                grep -Fxq "$name" "$bfile" && continue
                certificate_in_dir "$f" "$MOD_CERTS" && continue
                return 0
            done
        fi
    fi
    return 1
}

bind_into_ns() {
    local stage="$1" target="$2" pid="$3" nsenter
    [ -e "/proc/$pid/ns/mnt" ] || return 1
    nsenter=$(find_nsenter) || return 1
    $nsenter --mount="/proc/$pid/ns/mnt" -- /system/bin/mount --bind "$stage" "$target" 2>/dev/null
}

# 最小变更热更新：绝不无故删写已存在且内容一致的证书！
apex_slot_offset_ready() {
    local target="$1" bfile="$2" file name hash cand cname ok_slot f
    local cert_n=0 ph_n=0
    all_certs_in_dir "$target" || return 1
    for file in $(cert_list); do
        cert_n=$((cert_n + 1))
        name=${file##*/}
        hash=${name%%.*}
        ok_slot=0
        for cand in "$target/$hash".*; do
            [ -f "$cand" ] || continue
            cmp -s "$file" "$cand" || continue
            cname=${cand##*/}
            if [ ! -e "$SYSTEM_CACERTS/$cname" ] || ! cmp -s "$file" "$SYSTEM_CACERTS/$cname" 2>/dev/null; then
                ok_slot=1
                break
            fi
        done
        [ "$ok_slot" -eq 1 ] || return 1
    done
    if [ -s "$bfile" ]; then
        for f in "$target"/*; do
            [ -f "$f" ] || continue
            if is_placeholder_cert "$f"; then
                ph_n=$((ph_n + 1))
                continue
            fi
            name=${f##*/}
            grep -Fxq "$name" "$bfile" && continue
            certificate_in_dir "$f" "$MOD_CERTS" && continue
            return 1
        done
        [ "$ph_n" -eq "$cert_n" ] || return 1
    fi
    return 0
}

update_live_tmpfs_in_place() {
    local target="$1" bfile file name modf keep changed=0
    bfile=$(baseline_file_for "$target")
    if [ "$target" = "$APEX_CACERTS" ] && use_apex_slot_offset; then
        if apex_slot_offset_ready "$target" "$bfile"; then
            return 0
        fi
        if [ -s "$bfile" ]; then
            for file in "$target"/*; do
                [ -f "$file" ] || continue
                name=${file##*/}
                grep -Fxq "$name" "$bfile" && continue
                rm -f "$file" || return 1
            done
        fi
        if ! stage_certs_for_target "$target" "$target"; then
            log "原地槽位重排失败（$target）"
            return 1
        fi
        chown -R 0:0 "$target" 2>/dev/null || true
        chmod 0755 "$target" 2>/dev/null || true
        chmod 0644 "$target"/* 2>/dev/null || true
        set_context "$target" "$target" || true
        return 0
    fi
    if [ -s "$bfile" ]; then
        for file in "$target"/*; do
            [ -f "$file" ] || continue
            name=${file##*/}
            grep -Fxq "$name" "$bfile" && continue
            keep=0
            local fhash="${name%%.*}" mname mhash
            for modf in $(cert_list); do
                mname=${modf##*/}
                mhash=${mname%%.*}
                if [ "$fhash" = "$mhash" ] && cmp -s "$file" "$modf" 2>/dev/null; then
                    keep=1
                    break
                fi
            done
            if [ "$keep" -eq 0 ]; then
                rm -f "$file" || return 1
                changed=1
            fi
        done
    fi
    for file in $(cert_list); do
        if certificate_in_dir "$file" "$target"; then
            continue
        fi
        if ! add_stage_cert "$file" "$target"; then
            log "原地热更新证书失败：${file##*/}（$target）"
            return 1
        fi
        changed=1
    done
    if [ "$changed" -eq 1 ]; then
        chown -R 0:0 "$target" 2>/dev/null || true
        chmod 0755 "$target" 2>/dev/null || true
        chmod 0644 "$target"/* 2>/dev/null || true
        set_context "$target" "$target" || true
    fi
    return 0
}

# 早期无痕挂载（供 post-fs-data.sh 在 zygote 启动前一次性完成）
mount_target_early() {
    local target="$1" stock_dir stage total pids pid ok=0 failed=0
    [ "$(cert_count)" -gt 0 ] || return 0
    [ -d "$target" ] || return 1

    stock_dir=$(find_stock_cacerts_dir "$target")
    if [ -z "$stock_dir" ]; then
        log "安全阀拦截：找不到有效基线证书目录（$target）"
        return 1
    fi
    record_baseline "$target" "$stock_dir" || return 1

    stage=$(mktemp -d "/data/local/tmp/.qing-ca-$(target_kind "$target").XXXXXX" 2>/dev/null) || return 1
    chmod 0700 "$stage" 2>/dev/null || true
    if ! /system/bin/mount -t tmpfs tmpfs "$stage" 2>/dev/null; then
        rmdir "$stage" 2>/dev/null || true
        return 1
    fi

    cleanup_early() {
        /system/bin/umount "$stage" 2>/dev/null || true
        rmdir "$stage" 2>/dev/null || true
    }

    cp -fL "$stock_dir"/* "$stage/" 2>/dev/null || { cleanup_early; return 1; }
    total=$(count_certs_in "$stage")
    if [ "$total" -lt 10 ]; then
        log "安全阀拦截：基线证书数量异常（$total < 10），取消替换 $target"
        cleanup_early
        return 1
    fi

    if ! stage_certs_for_target "$target" "$stage"; then
        log "无法准备证书（$target）"
        cleanup_early
        return 1
    fi

    chown -R 0:0 "$stage" 2>/dev/null || true
    chmod 0755 "$stage" 2>/dev/null || true
    chmod 0644 "$stage"/* 2>/dev/null || true
    set_context "$target" "$stage" || true

    if ! /system/bin/mount --bind "$stage" "$target" 2>/dev/null; then
        log "早期全局 bind 挂载失败：$target"
        cleanup_early
        return 1
    fi

    pids=$(dedup_pids_by_ns $(collect_critical_pids))
    for pid in $pids; do
        if [ "/proc/$pid/root$target" -ef "$target" ]; then
            ok=$((ok + 1))
            continue
        fi
        if bind_into_ns "$stage" "$target" "$pid"; then
            ok=$((ok + 1))
        else
            failed=$((failed + 1))
        fi
    done

    cleanup_early
    log "早期无痕挂载 $target：基线 $total 张，就绪命名空间 $ok，失败 $failed"
    [ "$failed" -eq 0 ]
}

mount_target_clean() {
    local target="$1" include_apps="${2:-1}" expect_mode="${3:-all}"
    local stock_dir stage pids pid total ok=0 failed=0

    if [ "$(cert_count)" -eq 0 ] && ! is_tmpfs_mounted_on "$target"; then
        return 0
    fi

    if is_tmpfs_mounted_on "$target"; then
        update_live_tmpfs_in_place "$target" || return 1
        if [ "$include_apps" -eq 1 ]; then
            pids=$(dedup_pids_by_ns $(collect_critical_pids) $(collect_app_pids))
        else
            pids=$(dedup_pids_by_ns $(collect_critical_pids))
        fi
        stage=$(mktemp -d "/data/local/tmp/.qing-ca-stage.XXXXXX" 2>/dev/null) || return 1
        chmod 0700 "$stage" 2>/dev/null || true
        if /system/bin/mount --bind "$target" "$stage" 2>/dev/null; then
            for pid in $pids; do
                if [ "/proc/$pid/root$target" -ef "$target" ]; then
                    ok=$((ok + 1))
                    continue
                fi
                if ! ns_needs_sync "$pid" "$target" "$expect_mode"; then
                    ok=$((ok + 1))
                    continue
                fi
                if bind_into_ns "$stage" "$target" "$pid"; then
                    ok=$((ok + 1))
                else
                    failed=$((failed + 1))
                fi
            done
            /system/bin/umount "$stage" 2>/dev/null || true
        else
            failed=1
        fi
        rmdir "$stage" 2>/dev/null || true
        log "增量同步 $target：就绪命名空间 $ok，失败 $failed"
        [ "$failed" -eq 0 ]
        return $?
    fi

    mount_target_early "$target"
}

apply_target() {
    local target="$1" expect_mode="${2:-all}"
    mount_target_clean "$target" 1 "$expect_mode"
}

LOCK_DIR="$STATE_DIR/.lock.d"
LOCK_OWNED=0

overlay_unlock() {
    [ "${LOCK_OWNED:-0}" = "1" ] || return 0
    LOCK_OWNED=0
    rm -rf "$LOCK_DIR" 2>/dev/null || true
}

# 兼容 Android mksh（exec 9> 带 FD_CLOEXEC 导致 flock 报 Bad file descriptor）：
# 改用原子 mkdir 锁目录 + PID 存活探测，无外部依赖、全版本 Android 通用。
overlay_lock() {
    local attempt=0 old_pid=""
    mkdir -p "$STATE_DIR" || return 1
    while [ "$attempt" -lt 15 ]; do
        if mkdir "$LOCK_DIR" 2>/dev/null; then
            printf '%s\n' "$$" > "$LOCK_DIR/pid" 2>/dev/null || true
            LOCK_OWNED=1
            trap 'overlay_unlock' EXIT HUP INT TERM
            return 0
        fi
        old_pid=""
        [ -f "$LOCK_DIR/pid" ] && read -r old_pid < "$LOCK_DIR/pid" 2>/dev/null || true
        case "$old_pid" in
            ''|*[!0-9]*) old_pid="" ;;
        esac
        if [ -n "$old_pid" ] && [ -d "/proc/$old_pid" ] && kill -0 "$old_pid" 2>/dev/null; then
            attempt=$((attempt + 1))
            sleep 0.2 2>/dev/null || sleep 1
            continue
        fi
        if [ -n "$old_pid" ] || [ "$attempt" -ge 2 ]; then
            rm -rf "$LOCK_DIR" 2>/dev/null || true
            continue
        fi
        attempt=$((attempt + 1))
        sleep 0.1 2>/dev/null || sleep 1
    done
    return 1
}

apply_locked() {
    local targets target expect_mode="${1:-all}" failed=0
    if ! cert_dir_init; then
        echo partial
        return 1
    fi
    sync_mod_system_dir >/dev/null 2>&1 || true
    log_rotate
    targets=$(target_dirs)
    [ -n "$targets" ] || { echo partial; return 1; }
    for target in $targets; do
        if apply_target "$target" "$expect_mode" >&2; then
            log "已同步 $target"
        else
            log "同步存在异常：$target"
            failed=1
        fi
    done
    if [ "$failed" -eq 0 ]; then echo bind; else echo partial; fi
    return "$failed"
}

apply_all_targets() (
    overlay_lock || { echo partial; return 1; }
    local rc=0
    apply_locked "${1:-all}" || rc=$?
    overlay_unlock
    return "$rc"
)

# 纯只读检查：全局与关键命名空间是否已包含全部模块证书（不写文件、不动挂载）
targets_ready_readonly() {
    local certs targets tgt pids pid
    certs=$(cert_list)
    [ -n "$certs" ] || return 0
    targets=$(target_dirs)
    [ -n "$targets" ] || return 1
    for tgt in $targets; do
        all_certs_in_dir "$tgt" || return 1
    done
    [ "${QING_SKIP_NS_CHECK:-0}" = "1" ] && return 0
    pids=$(dedup_pids_by_ns $(collect_critical_pids))
    for tgt in $targets; do
        for pid in $pids; do
            [ -d "/proc/$pid/root$tgt" ] || continue
            all_certs_in_dir "/proc/$pid/root$tgt" || return 1
        done
    done
    return 0
}

verify_namespaces() {
    local certs targets tgt pids pid rc=0 checked=0
    certs=$(cert_list)
    if [ -z "$certs" ]; then
        echo "result=nocert"
        return 0
    fi
    targets=$(target_dirs)
    if [ -z "$targets" ]; then
        echo "result=partial"
        return 1
    fi
    pids=$(dedup_pids_by_ns $(collect_critical_pids) $(collect_app_pids))
    for tgt in $targets; do
        if ! all_certs_in_dir "$tgt"; then
            printf 'missing=global %s\n' "$tgt"
            rc=1
        fi
        for pid in $pids; do
            checked=$((checked + 1))
            if [ ! -d "/proc/$pid/root$tgt" ]; then
                continue
            fi
            local f
            for f in $certs; do
                if ! certificate_in_dir "$f" "/proc/$pid/root$tgt"; then
                    printf 'missing=%s pid=%s cert=%s\n' "$tgt" "$pid" "${f##*/}"
                    rc=1
                fi
            done
        done
    done
    echo "checked_ns=$checked"
    if [ "$rc" -eq 0 ]; then echo "result=ok"; else echo "result=partial"; fi
    return "$rc"
}

baseline_count() {
    local target bfile
    target=$(target_dir)
    bfile=$(baseline_file_for "$target")
    if [ -s "$bfile" ]; then
        wc -l < "$bfile" | tr -d ' '
        return 0
    fi
    local stock
    stock=$(find_stock_cacerts_dir "$target" 2>/dev/null)
    if [ -n "$stock" ]; then
        count_certs_in "$stock"
    else
        echo 0
    fi
}

status_report() {
    local api target targets current file inactive=0 names="" missing
    api=$(get_api)
    target=$(target_dir)
    echo "api=$api"
    echo "android=$(getprop ro.build.version.release 2>/dev/null)"
    echo "root=$(detect_root)"
    echo "module=$(module_state)"
    echo "target=$target"
    if [ -d "$target" ]; then echo target_exists=1; else echo target_exists=0; fi
    if [ -w "$target" ]; then echo target_writable=1; else echo target_writable=0; fi
    echo "target_total=$(count_certs_in "$target")"
    echo "module_total=$(cert_count)"
    targets=$(target_dirs)
    for file in $(cert_list); do
        missing=0
        [ -n "$targets" ] || missing=1
        for current in $targets; do
            certificate_in_dir "$file" "$current" || missing=1
        done
        if [ "$missing" -eq 1 ]; then
            inactive=$((inactive + 1))
            names="$names ${file##*/}"
        fi
    done
    echo "inactive=$inactive"
    echo "inactive_names=$names"
    echo "baseline=$(baseline_count)"
}
