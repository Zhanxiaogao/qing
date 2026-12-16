# 保留 Qing JNI 桥接与原生回调方法，防止 R8 混淆或裁剪导致 libqingcore.so 反射失败
-keep class com.qing.proxy.QingCoreJni { *; }
-keep interface com.qing.proxy.QingVpnCallbacks { *; }
-keep class com.qing.proxy.QingVpnService {
    public java.lang.String queryPackage(int, java.lang.String, int, java.lang.String, int);
    public boolean protectFd(int);
    public boolean protectLanFd(int);
}
-keep class * implements com.qing.proxy.QingVpnCallbacks {
    public java.lang.String queryPackage(int, java.lang.String, int, java.lang.String, int);
    public boolean protectFd(int);
    public boolean protectLanFd(int);
}
-keep class com.qing.proxy.MainActivity { *; }
-keep class com.qing.proxy.QingTileService { *; }
-keep class com.qing.proxy.QingOverlayService { *; }
-keep class com.qing.proxy.BreakpointActionReceiver { *; }
-keep class com.qing.proxy.CollabActionReceiver { *; }
-keep class com.qing.proxy.VpnPermissionActivity { *; }

# Flutter & AndroidX 标准保留规则
-keep class io.flutter.app.** { *; }
-keep class io.flutter.plugin.** { *; }
-keep class io.flutter.util.** { *; }
-keep class io.flutter.view.** { *; }
-keep class io.flutter.embedding.** { *; }
-dontwarn io.flutter.embedding.**
-dontwarn com.google.mlkit.**
-dontwarn com.google.android.gms.**
