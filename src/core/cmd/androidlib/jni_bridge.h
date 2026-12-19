#ifndef QING_JNI_BRIDGE_H
#define QING_JNI_BRIDGE_H

#include <stdlib.h>

// 由 Go 侧调用，通过 JNI 回调 Kotlin QingVpnService：
// 1. 反查连接归属的 Android 包名（返回值需调用方 free，失败返回 NULL）
char* qing_jni_query_package(int proto, const char* src_ip, int src_port, const char* dst_ip, int dst_port);

// 2. 调用 VpnService.protect(fd) 防止出站连接回流进 TUN
int qing_jni_protect_fd(int fd);

// 3. 保护局域网出站 socket 并优先绑定到当前活跃 Wi-Fi / 有线物理网卡，避免双网走错蜂窝链路
int qing_jni_protect_lan_fd(int fd);

// 4. Android Keystore AES/GCM 加解密（返回值需调用方 free，失败返回 NULL）
char* qing_jni_encrypt_secret(const char* plain);
char* qing_jni_decrypt_secret(const char* cipher);

// 5. 控制 Android VPN 抓包启停（action: "start" | "pause"；返回值需调用方 free，以 "err:" 开头表示失败）
char* qing_jni_control_capture(const char* action);

#endif // QING_JNI_BRIDGE_H
