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

val resolvedCompileSdk = rootProject.extra["resolvedCompileSdk"] as Int
val resolvedNdkVersion = rootProject.extra["resolvedNdkVersion"] as String

// 直接从 mobile/pubspec.yaml 解析版本真源，防止本地直接调用 gradlew 时
// 被未刷新的 local.properties 历史缓存（flutter.versionName）污染版本号。
val pubspecVersionPair: Pair<String?, Int?> = run {
    val f = rootProject.file("../pubspec.yaml")
    if (!f.isFile) {
        null to null
    } else {
        val re = Regex("""^\s*version:\s*([^\s+#]+)(?:\+(\d+))?""")
        var vName: String? = null
        var vCode: Int? = null
        for (line in f.readLines(Charsets.UTF_8)) {
            val m = re.find(line)
            if (m != null) {
                vName = m.groupValues[1].trim().ifEmpty { null }
                vCode = m.groupValues[2].trim().toIntOrNull()
                break
            }
        }
        vName to vCode
    }
}

val resolvedVersionName: String =
    project.findProperty("qingVersionName")?.toString()?.trim()?.ifEmpty { null }
        ?: pubspecVersionPair.first
        ?: flutter.versionName
val resolvedVersionCode: Int =
    project.findProperty("qingVersionCode")?.toString()?.trim()?.toIntOrNull()
        ?: pubspecVersionPair.second
        ?: flutter.versionCode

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
        versionCode = resolvedVersionCode
        versionName = resolvedVersionName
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
