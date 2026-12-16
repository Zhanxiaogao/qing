#!/system/bin/sh
# ============================================================================
# ctl.sh —— 唯一命令入口，被 WebUI / action.sh / 生命周期脚本调用
#
# 用法：
#   ctl.sh status              输出状态（key=value，一行一个）
#   ctl.sh apply               重新同步信任库与命名空间（最小变更、热生效）
#   ctl.sh sync                仅向缺失命名空间增量补挂
#   ctl.sh list                列出模块管理的证书（name<TAB>bytes<TAB>path）
#   ctl.sh put <hash> <src>    放入证书并立刻热生效
#   ctl.sh rm <name>           删除证书并立刻热撤销
#   ctl.sh import-user         从安卓用户证书区导入 PEM 到系统信任库
#   ctl.sh log [行数]          打印日志
#   ctl.sh baseline            显示本次开机的系统证书基线数量
#   ctl.sh verify              跨 mount namespace 校验是否真的生效
#   ctl.sh targets             列出可用于「导入」的候选用户证书目录
#   ctl.sh scan [目录]         浏览手机存储中的证书文件
# ============================================================================

_self="$0"
case "$_self" in
    */*) ;;
    *)
        if [ -r /proc/self/cmdline ]; then
            _cmd=$(tr '\0' '\n' < /proc/self/cmdline | grep -m1 'ctl\.sh' 2>/dev/null)
            case "$_cmd" in
                */*) _self="$_cmd" ;;
            esac
        fi
        ;;
esac
SELFDIR=${_self%/*}
case "$SELFDIR" in
    "$_self") SELFDIR=/data/adb/modules/qing-cert-magisk/bin ;;
esac
MODDIR=${MODDIR:-$SELFDIR/..}
MODDIR="${MODDIR%/bin/..}"
MODDIR="${MODDIR%/}"
. "$SELFDIR/lib.sh"

cmd="${1:-status}"
shift 2>/dev/null || true

case "$cmd" in

status)
    status_report
    ;;

apply)
    log "手动触发 apply"
    rc=0
    mode=$(apply_all_targets strict) || rc=$?
    echo "mode=$mode"
    status_report
    exit "$rc"
    ;;

sync)
    rc=0
    mode=$(apply_all_targets all) || rc=$?
    echo "mode=$mode"
    exit "$rc"
    ;;

list)
    cert_dir_init
    for f in $(cert_list); do
        name="${f##*/}"
        sz=$(wc -c < "$f" 2>/dev/null | tr -d ' ')
        echo "$name	$sz	$f"
    done
    ;;

put)
    hash="$1"
    src="$2"
    case "$hash" in
        [0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]) ;;
        *)
            echo "错误：hash 不合法（需要 8 位小写十六进制）: $hash" >&2
            exit 2
            ;;
    esac
    if [ ! -f "$src" ]; then
        echo "错误：源文件不存在: $src" >&2
        exit 3
    fi
    sz=$(wc -c < "$src" 2>/dev/null | tr -d ' ')
    if [ -z "$sz" ] || [ "$sz" -lt 100 ]; then
        echo "错误：文件太小，不是有效证书（$sz 字节）" >&2
        exit 4
    fi
    is_pem_cert "$src" || {
        echo "错误：不是 PEM 证书（缺 BEGIN CERTIFICATE 头）" >&2
        exit 5
    }
    overlay_lock || { echo "error=busy"; exit 8; }
    cert_dir_init || exit 6

    tgt=$(target_dir)
    n=0
    name=""
    while [ "$n" -lt 100 ]; do
        cand="$hash.$n"
        if [ ! -e "$MOD_CERTS/$cand" ] && { [ ! -d "$tgt" ] || [ ! -e "$tgt/$cand" ]; }; then
            name="$cand"
            break
        fi
        n=$((n + 1))
    done
    if [ -z "$name" ]; then
        echo "错误：找不到可用序号（同名证书过多）" >&2
        exit 7
    fi

    tmp=$(mktemp "$MOD_CERTS/.cert.XXXXXX") || exit 6
    trap 'rm -f "$tmp"; overlay_unlock' EXIT HUP INT TERM
    if ! cp "$src" "$tmp" || ! chmod 644 "$tmp" || ! mv -f "$tmp" "$MOD_CERTS/$name"; then
        echo "错误：写入模块目录失败" >&2
        exit 6
    fi
    log "put $name ($sz 字节)"
    rc=0
    mode=$(apply_locked strict) || rc=$?
    echo "name=$name"
    echo "mode=$mode"
    [ "$rc" -eq 0 ] || exit 8
    ;;

rm)
    name="$1"
    if ! valid_cert_name "$name"; then
        echo "错误：文件名不合法: $name" >&2
        exit 2
    fi
    overlay_lock || { echo "error=busy"; exit 8; }
    if [ ! -f "$MOD_CERTS/$name" ]; then
        echo "错误：模块里没有这张证书: $name" >&2
        exit 3
    fi
    rm -f "$MOD_CERTS/$name" || exit 6
    log "rm $name"
    rc=0
    mode=$(apply_locked strict) || rc=$?
    echo "name=$name"
    echo "mode=$mode"
    [ "$rc" -eq 0 ] || exit 8
    ;;

import-user)
    overlay_lock || { echo "error=busy"; exit 8; }
    cert_dir_init || exit 6
    imported=0
    for udir in /data/misc/user/0/cacerts-added /data/misc/keychain/cacerts-added; do
        [ -d "$udir" ] || continue
        for f in "$udir"/*; do
            [ -f "$f" ] || continue
            name="${f##*/}"
            valid_cert_name "$name" || continue
            is_pem_cert "$f" || continue
            if certificate_in_dir "$f" "$MOD_CERTS"; then
                continue
            fi
            hash=${name%%.*}
            slot=0
            while [ "$slot" -lt 100 ]; do
                cand="$hash.$slot"
                if [ ! -e "$MOD_CERTS/$cand" ]; then
                    cp "$f" "$MOD_CERTS/$cand" && chmod 644 "$MOD_CERTS/$cand" && {
                        imported=$((imported + 1))
                        echo "imported=$cand"
                    }
                    break
                fi
                slot=$((slot + 1))
            done
        done
    done
    if [ "$imported" -gt 0 ]; then
        rc=0
        mode=$(apply_locked strict) || rc=$?
        echo "count=$imported"
        echo "mode=$mode"
        exit "$rc"
    fi
    echo "count=0"
    echo "result=none"
    ;;

log)
    n="${1:-80}"
    [ -f "$LOG_FILE" ] || { echo "（暂无日志）"; exit 0; }
    tail -n "$n" "$LOG_FILE"
    ;;

baseline)
    sub="${1:-show}"
    case "$sub" in
        reset)
            echo "请重启以重新读取系统证书基线。" >&2
            exit 2
            ;;
        *)
            echo "baseline=$(baseline_count)"
            ;;
    esac
    ;;

targets)
    for d in /data/misc/user/0/cacerts-added \
             /data/misc/keychain/cacerts-added; do
        if [ -d "$d" ]; then
            n=$(count_certs_in "$d")
            echo "$d	$n	1"
        else
            echo "$d	0	0"
        fi
    done
    ;;

scan)
    dir="${1:-}"
    base=""
    for d in /sdcard /storage/emulated/0 /storage/self/primary; do
        if [ -d "$d" ]; then base="$d"; break; fi
    done
    if [ -z "$base" ]; then
        echo "error=nosdcard"
        exit 0
    fi
    [ -z "$dir" ] && dir="$base"
    case "$dir" in
        "$base"|"$base"/*) ;;
        *)
            case "$dir" in
                /storage/emulated/*|/storage/self/*) ;;
                *) dir="$base" ;;
            esac
            ;;
    esac
    if [ ! -d "$dir" ]; then
        echo "error=nodir"
        echo "cur=$dir"
        echo "base=$base"
        exit 0
    fi
    dir="${dir%/}"
    [ -z "$dir" ] && dir="/"
    if [ "$dir" = "$base" ]; then
        parent=""
    else
        parent="${dir%/*}"
        [ -z "$parent" ] && parent="$base"
        case "$parent" in
            "$base"|"$base"/*) ;;
            *) parent="$base" ;;
        esac
    fi
    ndir=0
    ncert=0
    for entry in "$dir"/*; do
        [ -d "$entry" ] || continue
        name="${entry##*/}"
        case "$name" in .*) continue ;; esac
        sub=$(ls -1A "$entry" 2>/dev/null | wc -l | tr -d ' ')
        echo "dir	$name	$sub"
        ndir=$((ndir + 1))
    done
    for entry in "$dir"/*; do
        [ -f "$entry" ] || continue
        name="${entry##*/}"
        case "$name" in
            .*|*~|*.tmp|*.part|*.crdownload) continue ;;
        esac
        iscert=0
        case "$name" in
            *.crt|*.CRT|*.pem|*.PEM|*.cer|*.CER|*.der|*.DER|\
            *.p7b|*.P7B|*.p7c|*.P7C|*.cert|*.CERT|*.ca|*.CA|*.0|*.1|*.2)
                iscert=1 ;;
        esac
        sz=$(wc -c < "$entry" 2>/dev/null | tr -d ' ')
        [ -z "$sz" ] && sz=0
        if [ "$sz" -gt 1048576 ] || [ "$sz" -lt 64 ]; then
            continue
        fi
        if [ "$iscert" = "0" ]; then
            head=$(od -An -tx1 -N32 "$entry" 2>/dev/null | tr -d ' \n')
            case "$head" in
                2d2d2d2d2d*|3081*|3082*|3083*) iscert=1 ;;
            esac
        fi
        [ "$iscert" = "1" ] || continue
        mt=$(stat -c %Y "$entry" 2>/dev/null)
        [ -z "$mt" ] && mt=0
        echo "file	$name	$sz	$mt	1"
        ncert=$((ncert + 1))
    done
    echo "cur=$dir"
    echo "parent=$parent"
    echo "base=$base"
    echo "count_dir=$ndir"
    echo "count_cert=$ncert"
    ;;

verify)
    verify_namespaces
    ;;

*)
    echo "未知命令: $cmd" >&2
    echo "可用命令: status apply sync list put rm import-user log baseline targets scan verify" >&2
    exit 1
    ;;
esac
