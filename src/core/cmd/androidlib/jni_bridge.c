//go:build android

#include <jni.h>
#include <pthread.h>
#include <stdlib.h>
#include <string.h>
#include <android/log.h>

#include "jni_bridge.h"
#include "_cgo_export.h"

#define QING_LOG_TAG "QingCoreJNI"
#define LOGI(...) __android_log_print(ANDROID_LOG_INFO, QING_LOG_TAG, __VA_ARGS__)
#define LOGE(...) __android_log_print(ANDROID_LOG_ERROR, QING_LOG_TAG, __VA_ARGS__)

static JavaVM* g_vm = NULL;
static pthread_key_t g_env_key;
static int g_env_key_ready = 0;

static pthread_mutex_t g_cb_mu = PTHREAD_MUTEX_INITIALIZER;
static jobject g_cb_obj = NULL;
static jmethodID g_mid_query_pkg = NULL;
static jmethodID g_mid_protect_fd = NULL;
static jmethodID g_mid_protect_lan_fd = NULL;
static jmethodID g_mid_encrypt_secret = NULL;
static jmethodID g_mid_decrypt_secret = NULL;
static jmethodID g_mid_control_capture = NULL;

// Go 线程首次回调 JNI 时附加到 JVM 并绑定线程私有析构，避免高并发短连接反复 Attach/Detach 拖慢协议栈。
static void detach_jni_thread(void* arg) {
    (void)arg;
    if (g_vm) {
        (*g_vm)->DetachCurrentThread(g_vm);
    }
}

static JNIEnv* acquire_jni_env(void) {
    if (!g_vm) return NULL;
    JNIEnv* env = NULL;
    jint stat = (*g_vm)->GetEnv(g_vm, (void**)&env, JNI_VERSION_1_6);
    if (stat == JNI_OK) {
        return env;
    }
    if (stat == JNI_EDETACHED) {
        if ((*g_vm)->AttachCurrentThread(g_vm, &env, NULL) != JNI_OK) {
            return NULL;
        }
        if (g_env_key_ready) {
            pthread_setspecific(g_env_key, (void*)1);
        }
        return env;
    }
    return NULL;
}

JNIEXPORT jint JNICALL JNI_OnLoad(JavaVM* vm, void* reserved) {
    (void)reserved;
    g_vm = vm;
    if (pthread_key_create(&g_env_key, detach_jni_thread) == 0) {
        g_env_key_ready = 1;
    }
    LOGI("libqingcore JNI_OnLoad ready");
    return JNI_VERSION_1_6;
}

static jstring cstr_to_jstring_and_free(JNIEnv* env, char* s) {
    if (!s) {
        return (*env)->NewStringUTF(env, "{}");
    }
    jstring js = (*env)->NewStringUTF(env, s);
    free(s);
    return js;
}

static char* jstring_to_cstr(JNIEnv* env, jstring js) {
    if (!js) {
        return strdup("");
    }
    const char* utf = (*env)->GetStringUTFChars(env, js, NULL);
    if (!utf) {
        return strdup("");
    }
    char* copy = strdup(utf);
    (*env)->ReleaseStringUTFChars(env, js, utf);
    return copy;
}

// ---- Go -> Kotlin 回调 ----

char* qing_jni_query_package(int proto, const char* src_ip, int src_port, const char* dst_ip, int dst_port) {
    JNIEnv* env = acquire_jni_env();
    if (!env) return NULL;

    // 在持锁期间为当前线程创建局部强引用快照，防止并发 DeleteGlobalRef 导致悬垂引用
    pthread_mutex_lock(&g_cb_mu);
    jobject localCb = (g_cb_obj && g_mid_query_pkg) ? (*env)->NewLocalRef(env, g_cb_obj) : NULL;
    jmethodID mid = g_mid_query_pkg;
    pthread_mutex_unlock(&g_cb_mu);
    if (!localCb || !mid) {
        if (localCb) (*env)->DeleteLocalRef(env, localCb);
        return NULL;
    }

    char* result = NULL;
    jstring jSrc = (*env)->NewStringUTF(env, src_ip ? src_ip : "");
    jstring jDst = (*env)->NewStringUTF(env, dst_ip ? dst_ip : "");
    jstring jRes = (jstring)(*env)->CallObjectMethod(
        env, localCb, mid, (jint)proto, jSrc, (jint)src_port, jDst, (jint)dst_port);

    if ((*env)->ExceptionCheck(env)) {
        (*env)->ExceptionClear(env);
    } else if (jRes) {
        const char* utf = (*env)->GetStringUTFChars(env, jRes, NULL);
        if (utf) {
            result = strdup(utf);
            (*env)->ReleaseStringUTFChars(env, jRes, utf);
        }
        (*env)->DeleteLocalRef(env, jRes);
    }

    if (jSrc) (*env)->DeleteLocalRef(env, jSrc);
    if (jDst) (*env)->DeleteLocalRef(env, jDst);
    (*env)->DeleteLocalRef(env, localCb);
    return result;
}

static int call_protect_method(int fd, int prefer_lan) {
    JNIEnv* env = acquire_jni_env();
    if (!env) return 0;

    pthread_mutex_lock(&g_cb_mu);
    jmethodID mid = prefer_lan ? g_mid_protect_lan_fd : g_mid_protect_fd;
    if (!mid) {
        mid = g_mid_protect_fd;
    }
    jobject localCb = (g_cb_obj && mid) ? (*env)->NewLocalRef(env, g_cb_obj) : NULL;
    pthread_mutex_unlock(&g_cb_mu);
    if (!localCb || !mid) {
        if (localCb) (*env)->DeleteLocalRef(env, localCb);
        return 0;
    }

    jboolean ok = (*env)->CallBooleanMethod(env, localCb, mid, (jint)fd);
    if ((*env)->ExceptionCheck(env)) {
        (*env)->ExceptionClear(env);
        ok = JNI_FALSE;
    }
    (*env)->DeleteLocalRef(env, localCb);
    return ok == JNI_TRUE ? 1 : 0;
}

int qing_jni_protect_fd(int fd) {
    return call_protect_method(fd, 0);
}

int qing_jni_protect_lan_fd(int fd) {
    return call_protect_method(fd, 1);
}

static char* call_string_callback(jmethodID* mid_ptr, const char* arg) {
    JNIEnv* env = acquire_jni_env();
    if (!env) return NULL;

    pthread_mutex_lock(&g_cb_mu);
    jmethodID mid = mid_ptr ? *mid_ptr : NULL;
    jobject localCb = (g_cb_obj && mid) ? (*env)->NewLocalRef(env, g_cb_obj) : NULL;
    pthread_mutex_unlock(&g_cb_mu);
    if (!localCb || !mid) {
        if (localCb) (*env)->DeleteLocalRef(env, localCb);
        return NULL;
    }

    char* result = NULL;
    jstring jArg = (*env)->NewStringUTF(env, arg ? arg : "");
    jstring jRes = (jstring)(*env)->CallObjectMethod(env, localCb, mid, jArg);
    if ((*env)->ExceptionCheck(env)) {
        (*env)->ExceptionClear(env);
    } else if (jRes) {
        const char* utf = (*env)->GetStringUTFChars(env, jRes, NULL);
        if (utf) {
            result = strdup(utf);
            (*env)->ReleaseStringUTFChars(env, jRes, utf);
        }
        (*env)->DeleteLocalRef(env, jRes);
    }
    if (jArg) (*env)->DeleteLocalRef(env, jArg);
    (*env)->DeleteLocalRef(env, localCb);
    return result;
}

char* qing_jni_encrypt_secret(const char* plain) {
    return call_string_callback(&g_mid_encrypt_secret, plain);
}

char* qing_jni_decrypt_secret(const char* cipher) {
    return call_string_callback(&g_mid_decrypt_secret, cipher);
}

char* qing_jni_control_capture(const char* action) {
    return call_string_callback(&g_mid_control_capture, action);
}

// ---- Kotlin -> Go JNI 导出 ----

JNIEXPORT void JNICALL
Java_com_qing_proxy_QingCoreJni_nativeRegisterCallbacks(JNIEnv* env, jobject thiz, jobject cb) {
    (void)thiz;
    pthread_mutex_lock(&g_cb_mu);
    if (g_cb_obj) {
        (*env)->DeleteGlobalRef(env, g_cb_obj);
        g_cb_obj = NULL;
        g_mid_query_pkg = NULL;
        g_mid_protect_fd = NULL;
        g_mid_protect_lan_fd = NULL;
        g_mid_encrypt_secret = NULL;
        g_mid_decrypt_secret = NULL;
        g_mid_control_capture = NULL;
    }
    if (cb) {
        jclass cls = (*env)->GetObjectClass(env, cb);
        g_cb_obj = (*env)->NewGlobalRef(env, cb);
        g_mid_query_pkg = (*env)->GetMethodID(
            env, cls, "queryPackage", "(ILjava/lang/String;ILjava/lang/String;I)Ljava/lang/String;");
        g_mid_protect_fd = (*env)->GetMethodID(env, cls, "protectFd", "(I)Z");
        g_mid_protect_lan_fd = (*env)->GetMethodID(env, cls, "protectLanFd", "(I)Z");
        if ((*env)->ExceptionCheck(env)) {
            (*env)->ExceptionClear(env);
            g_mid_protect_lan_fd = g_mid_protect_fd;
        }
        g_mid_encrypt_secret = (*env)->GetMethodID(env, cls, "encryptSecret", "(Ljava/lang/String;)Ljava/lang/String;");
        if ((*env)->ExceptionCheck(env)) {
            (*env)->ExceptionClear(env);
            g_mid_encrypt_secret = NULL;
        }
        g_mid_decrypt_secret = (*env)->GetMethodID(env, cls, "decryptSecret", "(Ljava/lang/String;)Ljava/lang/String;");
        if ((*env)->ExceptionCheck(env)) {
            (*env)->ExceptionClear(env);
            g_mid_decrypt_secret = NULL;
        }
        g_mid_control_capture = (*env)->GetMethodID(env, cls, "controlCapture", "(Ljava/lang/String;)Ljava/lang/String;");
        if ((*env)->ExceptionCheck(env)) {
            (*env)->ExceptionClear(env);
            g_mid_control_capture = NULL;
        }
        (*env)->DeleteLocalRef(env, cls);
    }
    pthread_mutex_unlock(&g_cb_mu);
}

JNIEXPORT void JNICALL
Java_com_qing_proxy_QingCoreJni_nativeClearCallbacks(JNIEnv* env, jobject thiz) {
    (void)thiz;
    pthread_mutex_lock(&g_cb_mu);
    if (g_cb_obj) {
        (*env)->DeleteGlobalRef(env, g_cb_obj);
        g_cb_obj = NULL;
        g_mid_query_pkg = NULL;
        g_mid_protect_fd = NULL;
        g_mid_protect_lan_fd = NULL;
        g_mid_encrypt_secret = NULL;
        g_mid_decrypt_secret = NULL;
        g_mid_control_capture = NULL;
    }
    pthread_mutex_unlock(&g_cb_mu);
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeStartCore(
    JNIEnv* env, jobject thiz, jstring dataDir, jint proxyPort, jint apiPort) {
    (void)thiz;
    char* dir = jstring_to_cstr(env, dataDir);
    char* res = QingStartCore(dir, (int)proxyPort, (int)apiPort);
    free(dir);
    return cstr_to_jstring_and_free(env, res);
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeStopCore(JNIEnv* env, jobject thiz) {
    (void)thiz;
    return cstr_to_jstring_and_free(env, QingStopCore());
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeStartTun(
    JNIEnv* env, jobject thiz, jint tunFd, jint mtu, jstring mode,
    jstring collabAddr, jboolean blockQuic, jstring dnsServer) {
    (void)thiz;
    char* cMode = jstring_to_cstr(env, mode);
    char* cCollab = jstring_to_cstr(env, collabAddr);
    char* cDns = jstring_to_cstr(env, dnsServer);
    char* res = QingStartTun((int)tunFd, (int)mtu, cMode, cCollab, blockQuic == JNI_TRUE ? 1 : 0, cDns);
    free(cMode);
    free(cCollab);
    free(cDns);
    return cstr_to_jstring_and_free(env, res);
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeStopTun(JNIEnv* env, jobject thiz) {
    (void)thiz;
    return cstr_to_jstring_and_free(env, QingStopTun());
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeUpdateMode(
    JNIEnv* env, jobject thiz, jstring mode, jstring collabAddr) {
    (void)thiz;
    char* cMode = jstring_to_cstr(env, mode);
    char* cCollab = jstring_to_cstr(env, collabAddr);
    char* res = QingUpdateMode(cMode, cCollab);
    free(cMode);
    free(cCollab);
    return cstr_to_jstring_and_free(env, res);
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeUpdateNetwork(
    JNIEnv* env, jobject thiz, jstring dnsServersCsv) {
    (void)thiz;
    char* cDns = jstring_to_cstr(env, dnsServersCsv);
    char* res = QingUpdateNetwork(cDns);
    free(cDns);
    return cstr_to_jstring_and_free(env, res);
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeGetStatus(JNIEnv* env, jobject thiz) {
    (void)thiz;
    return cstr_to_jstring_and_free(env, QingGetStatus());
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeDiscoverDesktops(JNIEnv* env, jobject thiz, jint timeoutMs) {
    (void)thiz;
    return cstr_to_jstring_and_free(env, QingDiscoverDesktops((int)timeoutMs));
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativePingDesktop(JNIEnv* env, jobject thiz, jstring addr) {
    (void)thiz;
    char* cAddr = jstring_to_cstr(env, addr);
    char* res = QingPingDesktop(cAddr);
    free(cAddr);
    return cstr_to_jstring_and_free(env, res);
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativePushAppInfo(
    JNIEnv* env, jobject thiz, jstring addr, jstring deviceName, jstring appsJson) {
    (void)thiz;
    char* cAddr = jstring_to_cstr(env, addr);
    char* cDev = jstring_to_cstr(env, deviceName);
    char* cApps = jstring_to_cstr(env, appsJson);
    char* res = QingPushAppInfo(cAddr, cDev, cApps);
    free(cAddr);
    free(cDev);
    free(cApps);
    return cstr_to_jstring_and_free(env, res);
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeSetUpstreamProxy(JNIEnv* env, jobject thiz, jstring upstreamUrl) {
    (void)thiz;
    char* cUrl = jstring_to_cstr(env, upstreamUrl);
    char* res = QingSetUpstreamProxy(cUrl);
    free(cUrl);
    return cstr_to_jstring_and_free(env, res);
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeInstallCollabSubCA(
    JNIEnv* env, jobject thiz, jstring rootPem, jstring subCertPem, jstring subKeyPem, jstring desktopName) {
    (void)thiz;
    char* cRoot = jstring_to_cstr(env, rootPem);
    char* cSubCert = jstring_to_cstr(env, subCertPem);
    char* cSubKey = jstring_to_cstr(env, subKeyPem);
    char* cDesk = jstring_to_cstr(env, desktopName);
    char* res = QingInstallCollabSubCA(cRoot, cSubCert, cSubKey, cDesk);
    free(cRoot);
    free(cSubCert);
    free(cSubKey);
    free(cDesk);
    return cstr_to_jstring_and_free(env, res);
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeClearCollabSubCA(JNIEnv* env, jobject thiz, jboolean regenerate) {
    (void)thiz;
    return cstr_to_jstring_and_free(env, QingClearCollabSubCA(regenerate == JNI_TRUE ? 1 : 0));
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeSetMCPLan(
    JNIEnv* env, jobject thiz, jboolean enabled, jint port, jboolean autoEnableToken) {
    (void)thiz;
    return cstr_to_jstring_and_free(
        env,
        QingSetMCPLan(enabled == JNI_TRUE ? 1 : 0, (int)port, autoEnableToken == JNI_TRUE ? 1 : 0));
}

JNIEXPORT jstring JNICALL
Java_com_qing_proxy_QingCoreJni_nativeGetMCPLanStatus(JNIEnv* env, jobject thiz) {
    (void)thiz;
    return cstr_to_jstring_and_free(env, QingGetMCPLanStatus());
}
