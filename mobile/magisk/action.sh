#!/system/bin/sh
MODDIR=${0%/*}
. "$MODDIR/bin/lib.sh"

cert_dir_init

echo "════════════════════════════════════════"
echo "  Qing Cert · 状态与核验"
echo "════════════════════════════════════════"
echo "Android: $(getprop ro.build.version.release 2>/dev/null) (API $(get_api))"
echo "Root:    $(detect_root)"
echo "数据目录: $MOD_CERTS"
echo ""

pdns_mode=$(settings get global private_dns_mode 2>/dev/null)
if [ "$pdns_mode" = "hostname" ]; then
    pdns_host=$(settings get global private_dns_specifier 2>/dev/null)
    echo "! 警告：系统「私人 DNS」已开启 ($pdns_host)"
    echo "  这会导致 Clash 劫持不到域名，Flutter 抓包易因 IP 证书不匹配失败。"
    echo "  建议设为「自动」或「关闭」。"
    echo ""
fi

n=$(cert_count)
echo "本模块管理的证书: $n 张"
badfmt=0
badname=0
for f in "$MOD_CERTS"/*; do
    [ -f "$f" ] || continue
    name="${f##*/}"
    if ! valid_cert_name "$name"; then
        is_pem_cert "$f" && {
            echo "  ! $name  文件名不合规（需 <8位hash>.0），不会生效"
            badname=$((badname + 1))
        }
        continue
    fi
    if ! is_pem_cert "$f"; then
        echo "  ! $name  不是 PEM（系统不会加载）"
        badfmt=$((badfmt + 1))
    fi
done
echo ""

rc=0
mode="readonly-ok"
if [ "$n" -gt 0 ] && ! targets_ready_readonly; then
    echo "── 检测到缺失命名空间，执行最小变更同步 ──"
    mode=$(apply_all_targets strict) || rc=1
    echo "同步结果：$mode"
    echo ""
else
    echo "── 信任库已全量就绪（未改动挂载） ──"
    echo ""
fi

total_miss=0
for t in $(target_dirs); do
    echo "目标 $t"
    ok=0
    miss=0
    for f in $(cert_list); do
        name="${f##*/}"
        if certificate_in_dir "$f" "$t"; then
            ok=$((ok + 1))
        else
            echo "  ✗ $name（未生效）"
            miss=$((miss + 1))
        fi
    done
    echo "  ✓ $ok 张生效，$miss 张缺失；信任库共 $(count_certs_in "$t") 张"
    echo ""
    total_miss=$((total_miss + miss))
done

echo "── 跨命名空间核验 ──"
v_out=$(verify_namespaces)
v_rc=$?
echo "$v_out"
echo ""

if [ "$n" = "0" ] && [ "$badname" = "0" ] && [ "$rc" = "0" ]; then
    echo "还没有证书。把 PEM 放进 $MOD_CERTS 后点一次本按钮。"
elif [ "$total_miss" = "0" ] && [ "$badfmt" = "0" ] && [ "$badname" = "0" ] && [ "$rc" = "0" ] && [ "$v_rc" = "0" ]; then
    echo "✓ 全部目标与关键命名空间均生效"
else
    rc=1
    echo "! 存在未生效或异常项（miss=$total_miss, badfmt=$badfmt, badname=$badname, verify=$v_rc, mode=$mode）"
    echo "最近日志："
    tail -n 15 "$LOG_FILE" 2>/dev/null
fi

echo ""
echo "详细日志: cat $LOG_FILE"

if [ -n "${KSU:-}" ] || [ -n "${APATCH:-}" ]; then
    echo ""
    echo "（10 秒后关闭）"
    sleep 10
fi
exit "$rc"
