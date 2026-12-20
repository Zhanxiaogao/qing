package com.qing.proxy

import android.content.Context
import android.content.res.Configuration
import android.os.Build
import androidx.annotation.PluralsRes
import androidx.annotation.StringRes
import java.util.Locale

/**
 * 零 AppCompat 依赖的多语言资源辅助类（兼容 Android 8–15）。
 * 匹配规则与回退目标由 QingLocaleRegistry（i18n/locales.json 生成）驱动。
 */
object QingLocaleHelper {

    private fun matchPattern(s: String, pat: String): Boolean =
        if (pat.endsWith("*")) s.startsWith(pat.dropLast(1)) else s == pat

    private fun matchCode(raw: String?): String? {
        val lower = (raw ?: "").trim().split('.')[0].split('@')[0]
            .lowercase(Locale.ROOT).replace('_', '-')
        if (lower.isEmpty()) return null
        for (rule in QingLocaleRegistry.matchRules) {
            for (pat in rule.patterns) {
                if (matchPattern(lower, pat)) return rule.code
            }
        }
        return null
    }

    fun normalizeMode(raw: String?): String {
        val s = (raw ?: "").trim()
        if (s.isEmpty() || s.equals("system", ignoreCase = true)) return "system"
        return matchCode(s) ?: "system"
    }

    private fun formatLocaleTag(loc: Locale): String = buildString {
        append(loc.language)
        if (loc.script.isNotEmpty()) append("-").append(loc.script)
        if (loc.country.isNotEmpty()) append("-").append(loc.country)
    }

    fun resolveLocale(mode: String?, deviceLocale: Locale = Locale.getDefault()): Locale {
        return resolveLocaleFromList(mode, listOf(deviceLocale))
    }

    fun resolveLocaleFromList(mode: String?, deviceLocales: List<Locale>): Locale {
        val norm = normalizeMode(mode)
        if (norm != "system") return QingLocaleRegistry.toJavaLocale(norm)
        for (loc in deviceLocales) {
            val matched = matchCode(formatLocaleTag(loc))
            if (matched != null) return QingLocaleRegistry.toJavaLocale(matched)
        }
        return QingLocaleRegistry.toJavaLocale(QingLocaleRegistry.SYSTEM_FALLBACK_CODE)
    }

    fun localizedContext(base: Context): Context {
        val mode = QingPrefs.getAppLocale(base)
        val systemLocales = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
            val list = base.resources.configuration.locales
            List(list.size()) { idx -> list[idx] }
        } else {
            listOf(Locale.getDefault())
        }
        val target = resolveLocaleFromList(mode, systemLocales.ifEmpty { listOf(Locale.getDefault()) })
        val cfg = Configuration(base.resources.configuration)
        cfg.setLocale(target)
        return base.createConfigurationContext(cfg)
    }

    fun getString(base: Context, @StringRes resId: Int, vararg args: Any): String {
        val ctx = localizedContext(base)
        return if (args.isEmpty()) ctx.getString(resId) else ctx.getString(resId, *args)
    }

    fun getQuantityString(
        base: Context,
        @PluralsRes resId: Int,
        quantity: Int,
        vararg args: Any,
    ): String {
        val ctx = localizedContext(base)
        return if (args.isEmpty()) {
            ctx.resources.getQuantityString(resId, quantity)
        } else {
            ctx.resources.getQuantityString(resId, quantity, *args)
        }
    }
}
