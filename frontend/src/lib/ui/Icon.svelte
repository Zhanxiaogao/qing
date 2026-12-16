<script lang="ts">
  // 统一图标原语：引用内核强缓存单一 SVG Sprite（/web/icons/sprite.svg?v=<hash8>）。
  // 仅从 icon-names.ts 导入 URL 与类型，保持 ICON_NAMES 数组可被 Vite Tree-shaking 剔除。
  import { ICON_SPRITE_URL, type IconName } from './icon-names';

  let {
    name,
    size,
    class: className = '',
    ariaLabel,
  }: {
    name: IconName;
    size?: number | string;
    class?: string;
    ariaLabel?: string;
  } = $props();
</script>

<svg
  class={className || undefined}
  viewBox="0 0 24 24"
  fill="currentColor"
  width={size}
  height={size}
  aria-hidden={ariaLabel ? undefined : 'true'}
  aria-label={ariaLabel}
  role={ariaLabel ? 'img' : undefined}
>
  <use href={`${ICON_SPRITE_URL}#${name}`} />
</svg>
