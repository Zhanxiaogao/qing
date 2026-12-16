import java.util.Properties
import java.io.FileInputStream

plugins {
    id("com.android.application")
    id("kotlin-android")
    id("dev.flutter.flutter-gradle-plugin")
}

val keystorePropsFile = rootProject.file("key.properties")
val keystoreProps = Properties().apply {
    if (keystorePropsFile.exists()) {
        FileInputStream(keystorePropsFile).use { load(it) }
    }
}

val localPropsFile = rootProject.file("local.properties")
val localProps = Properties().apply {
    if (localPropsFile.exists()) {
        FileInputStream(localPropsFile).use { load(it) }
    }
}
val sdkDirPath = localProps.getProperty("sdk.dir")
    ?: System.getenv("ANDROID_HOME")
    ?: System.getenv("ANDROID_SDK_ROOT")
val resolvedCompileSdk = run {
    val preferred = 35
    if (sdkDirPath != null) {
        val sdkDir = File(sdkDirPath)
        if (!File(sdkDir, "platforms/android-$preferred").exists() &&
            File(sdkDir, "platforms/android-36").exists()
        ) {
            36
        } else {
            preferred
        }
    } else {
        preferred
    }
}
val resolvedNdkVersion = run {
    val preferred = "29.0.14206865"
    if (sdkDirPath != null) {
        val ndkDir = File(sdkDirPath, "ndk")
        if (File(ndkDir, preferred).exists()) {
            preferred
        } else {
            ndkDir.listFiles()?.filter { it.isDirectory }?.map { it.name }?.sorted()?.lastOrNull()
                ?: preferred
        }
    } else {
        preferred
    }
}

android {
    namespace = "com.qing.proxy"
    compileSdk = resolvedCompileSdk
    buildToolsVersion = "35.0.0"
    ndkVersion = resolvedNdkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        applicationId = "com.qing.proxy"
        minSdk = 26
        targetSdk = 35
        versionCode = flutter.versionCode
        versionName = flutter.versionName
        if (project.findProperty("split-per-abi")?.toString()?.toBoolean() != true) {
            ndk {
                abiFilters += listOf("x86_64", "arm64-v8a")
            }
        }
    }

    signingConfigs {
        if (keystorePropsFile.exists()) {
            create("release") {
                storeFile = rootProject.file(keystoreProps.getProperty("storeFile"))
                storePassword = keystoreProps.getProperty("storePassword")
                keyAlias = keystoreProps.getProperty("keyAlias")
                keyPassword = keystoreProps.getProperty("keyPassword")
            }
        }
    }

    packaging {
        jniLibs {
            // 开启 .so 压缩打包，显著降低 APK 分发体积（直降 50%+）
            useLegacyPackaging = true
        }
        resources {
            excludes += setOf(
                "META-INF/DEPENDENCIES",
                "META-INF/*.kotlin_module",
                "DebugProbesKt.bin",
            )
            merges += setOf(
                "META-INF/NOTICE*",
            )
            pickFirsts += setOf(
                "META-INF/LICENSE*",
                "META-INF/AL2.0",
                "META-INF/LGPL2.1",
            )
        }
    }

    val generatedNoticesRoot = layout.buildDirectory.dir("generated/qingNotices")
    sourceSets {
        getByName("main") {
            assets.srcDir(generatedNoticesRoot)
        }
    }

    buildTypes {
        release {
            val releaseSign = signingConfigs.findByName("release")
            val isCI = System.getenv("CI")?.equals("true", ignoreCase = true) == true
            val allowDebugFallback = !isCI &&
                project.findProperty("require-release-signing")?.toString()?.toBoolean() != true
            if (releaseSign != null) {
                signingConfig = releaseSign
            } else if (allowDebugFallback) {
                // 本地非 CI 开发构建允许临时使用 debug 签名方便自测；CI/正式发布禁止静默用公开 debug 密钥签名。
                println("WARNING: key.properties not found; signing local release APK with debug key.")
                signingConfig = signingConfigs.getByName("debug")
            } else {
                // CI 无正式签名密钥时产出明确未签名（unsigned）产物，避免公开发布被已知 debug 密钥签名的 APK。
                signingConfig = null
            }
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}

val syncProjectLicenses by tasks.registering(Copy::class) {
    from(rootProject.file("../../LICENSE"))
    from(rootProject.file("../../THIRD_PARTY_NOTICES.md"))
    into(layout.buildDirectory.dir("generated/qingNotices/notices"))
}

tasks.named("preBuild").configure {
    dependsOn(syncProjectLicenses)
}
