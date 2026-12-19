import java.io.File
import java.io.FileInputStream
import java.util.Properties

allprojects {
    repositories {
        maven { url = uri("https://maven.aliyun.com/repository/google") }
        maven { url = uri("https://maven.aliyun.com/repository/public") }
        maven { url = uri("https://storage.flutter-io.cn/download.flutter.io") }
        google()
        mavenCentral()
    }
}

// 统一解析本地/CI 已完整安装的 compileSdk 与 NDK 版本，
// 防止第三方 Flutter 插件沿用 flutter.ndkVersion / compileSdk 36 触发 Gradle 隐式联网下载失败。
val rootLocalProps = Properties().apply {
    val f = rootProject.file("local.properties")
    if (f.exists()) {
        FileInputStream(f).use { load(it) }
    }
}
val resolvedSdkDirPath: String? = rootLocalProps.getProperty("sdk.dir")
    ?: System.getenv("ANDROID_HOME")
    ?: System.getenv("ANDROID_SDK_ROOT")

val resolvedCompileSdk: Int = run {
    val preferred = 35
    if (resolvedSdkDirPath != null) {
        val sdkDir = File(resolvedSdkDirPath)
        val hasPreferred = File(sdkDir, "platforms/android-$preferred/android.jar").isFile
        val has36 = File(sdkDir, "platforms/android-36/android.jar").isFile
        if (!hasPreferred && has36) 36 else preferred
    } else {
        preferred
    }
}

val resolvedNdkVersion: String = run {
    val preferred = "29.0.14206865"
    if (resolvedSdkDirPath != null) {
        val ndkDir = File(resolvedSdkDirPath, "ndk")
        // 仅认可含 source.properties 的完整 NDK 目录，跳过下载中断留下的残缺目录。
        if (File(ndkDir, "$preferred/source.properties").isFile) {
            preferred
        } else {
            ndkDir.listFiles()
                ?.filter { it.isDirectory && File(it, "source.properties").isFile }
                ?.map { it.name }
                ?.sorted()
                ?.lastOrNull()
                ?: preferred
        }
    } else {
        preferred
    }
}

extra["resolvedCompileSdk"] = resolvedCompileSdk
extra["resolvedNdkVersion"] = resolvedNdkVersion

val newBuildDir: Directory =
    rootProject.layout.buildDirectory
        .dir("../../build")
        .get()
rootProject.layout.buildDirectory.value(newBuildDir)

subprojects {
    val newSubprojectBuildDir: Directory = newBuildDir.dir(project.name)
    project.layout.buildDirectory.value(newSubprojectBuildDir)
}
subprojects {
    project.evaluationDependsOn(":app")
}

// 在 AGP finalizeDsl 阶段统一对齐所有 Android 子工程（含 :jni、:mobile_scanner 等插件）的 SDK 与 NDK。
subprojects {
    val applyPinnedAndroidVersions: (Any) -> Unit = { androidExt ->
        try {
            val mNdk = androidExt.javaClass.methods.firstOrNull {
                it.name == "setNdkVersion" && it.parameterCount == 1
            }
            mNdk?.invoke(androidExt, resolvedNdkVersion)
        } catch (_: Exception) {
        }
        try {
            val mGetSdk = androidExt.javaClass.methods.firstOrNull {
                it.name == "getCompileSdk" && it.parameterCount == 0
            }
            val curSdk = (mGetSdk?.invoke(androidExt) as? Number)?.toInt()
            if (curSdk == null || curSdk > resolvedCompileSdk) {
                val mSetSdk = androidExt.javaClass.methods.firstOrNull {
                    it.name == "setCompileSdk" && it.parameterCount == 1 &&
                        (it.parameterTypes[0] == Int::class.javaPrimitiveType ||
                            it.parameterTypes[0] == Integer::class.java)
                }
                mSetSdk?.invoke(androidExt, resolvedCompileSdk)
            }
        } catch (_: Exception) {
        }
    }

    val hookAndroidComponents: () -> Unit = {
        val comps = extensions.findByName("androidComponents")
        if (comps != null) {
            try {
                val finalizeMethod = comps.javaClass.methods.firstOrNull {
                    it.name == "finalizeDsl" &&
                        it.parameterCount == 1 &&
                        it.parameterTypes[0].name == "kotlin.jvm.functions.Function1"
                } ?: comps.javaClass.methods.firstOrNull {
                    it.name == "finalizeDsl" && it.parameterCount == 1
                }
                if (finalizeMethod != null) {
                    val paramType = finalizeMethod.parameterTypes[0]
                    if (paramType.name == "kotlin.jvm.functions.Function1") {
                        val fn: (Any) -> Unit = { dsl -> applyPinnedAndroidVersions(dsl) }
                        finalizeMethod.invoke(comps, fn)
                    } else {
                        finalizeMethod.invoke(
                            comps,
                            Action<Any> { applyPinnedAndroidVersions(this) },
                        )
                    }
                }
            } catch (_: Exception) {
            }
        }
    }

    plugins.withId("com.android.application") { hookAndroidComponents() }
    plugins.withId("com.android.library") { hookAndroidComponents() }
}

tasks.register<Delete>("clean") {
    delete(rootProject.layout.buildDirectory)
}
