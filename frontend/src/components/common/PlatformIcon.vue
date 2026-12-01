<template>
  <!-- Claude/Anthropic logo -->
  <svg v-if="platform === 'anthropic'" :class="sizeClass" viewBox="0 0 16 16" fill="currentColor">
    <path
      d="m3.127 10.604 3.135-1.76.053-.153-.053-.085H6.11l-.525-.032-1.791-.048-1.554-.065-1.505-.08-.38-.081L0 7.832l.036-.234.32-.214.455.04 1.009.069 1.513.105 1.097.064 1.626.17h.259l.036-.105-.089-.065-.068-.064-1.566-1.062-1.695-1.121-.887-.646-.48-.327-.243-.306-.104-.67.435-.48.585.04.15.04.593.456 1.267.981 1.654 1.218.242.202.097-.068.012-.049-.109-.181-.9-1.626-.96-1.655-.428-.686-.113-.411a2 2 0 0 1-.068-.484l.496-.674L4.446 0l.662.089.279.242.411.94.666 1.48 1.033 2.014.302.597.162.553.06.17h.105v-.097l.085-1.134.157-1.392.154-1.792.052-.504.25-.605.497-.327.387.186.319.456-.045.294-.19 1.23-.37 1.93-.243 1.29h.142l.161-.16.654-.868 1.097-1.372.484-.545.565-.601.363-.287h.686l.505.751-.226.775-.707.895-.585.759-.839 1.13-.524.904.048.072.125-.012 1.897-.403 1.024-.186 1.223-.21.553.258.06.263-.218.536-1.307.323-1.533.307-2.284.54-.028.02.032.04 1.029.098.44.024h1.077l2.005.15.525.346.315.424-.053.323-.807.411-3.631-.863-.872-.218h-.12v.073l.726.71 1.331 1.202 1.667 1.55.084.383-.214.302-.226-.032-1.464-1.101-.565-.497-1.28-1.077h-.084v.113l.295.432 1.557 2.34.08.718-.112.234-.404.141-.444-.08-.911-1.28-.94-1.44-.759-1.291-.093.053-.448 4.821-.21.246-.484.186-.403-.307-.214-.496.214-.98.258-1.28.21-1.016.19-1.263.112-.42-.008-.028-.092.012-.953 1.307-1.448 1.957-1.146 1.227-.274.109-.477-.247.045-.44.266-.39 1.586-2.018.956-1.25.617-.723-.004-.105h-.036l-4.212 2.736-.75.096-.324-.302.04-.496.154-.162 1.267-.871z"
    />
  </svg>
  <!-- OpenAI logo -->
  <svg v-else-if="platform === 'openai'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path
      d="M22.282 9.821a5.985 5.985 0 0 0-.516-4.91 6.046 6.046 0 0 0-6.51-2.9A6.065 6.065 0 0 0 4.981 4.18a5.985 5.985 0 0 0-3.998 2.9 6.046 6.046 0 0 0 .743 7.097 5.98 5.98 0 0 0 .51 4.911 6.051 6.051 0 0 0 6.515 2.9A5.985 5.985 0 0 0 13.26 24a6.056 6.056 0 0 0 5.772-4.206 5.99 5.99 0 0 0 3.997-2.9 6.056 6.056 0 0 0-.747-7.073zM13.26 22.43a4.476 4.476 0 0 1-2.876-1.04l.141-.081 4.779-2.758a.795.795 0 0 0 .392-.681v-6.737l2.02 1.168a.071.071 0 0 1 .038.052v5.583a4.504 4.504 0 0 1-4.494 4.494zM3.6 18.304a4.47 4.47 0 0 1-.535-3.014l.142.085 4.783 2.759a.771.771 0 0 0 .78 0l5.843-3.369v2.332a.08.08 0 0 1-.033.062L9.74 19.95a4.5 4.5 0 0 1-6.14-1.646zM2.34 7.896a4.485 4.485 0 0 1 2.366-1.973V11.6a.766.766 0 0 0 .388.676l5.815 3.355-2.02 1.168a.076.076 0 0 1-.071 0l-4.83-2.786A4.504 4.504 0 0 1 2.34 7.872zm16.597 3.855l-5.833-3.387L15.119 7.2a.076.076 0 0 1 .071 0l4.83 2.791a4.494 4.494 0 0 1-.676 8.105v-5.678a.79.79 0 0 0-.407-.667zm2.01-3.023l-.141-.085-4.774-2.782a.776.776 0 0 0-.785 0L9.409 9.23V6.897a.066.066 0 0 1 .028-.061l4.83-2.787a4.5 4.5 0 0 1 6.68 4.66zm-12.64 4.135l-2.02-1.164a.08.08 0 0 1-.038-.057V6.075a4.5 4.5 0 0 1 7.375-3.453l-.142.08L8.704 5.46a.795.795 0 0 0-.393.681zm1.097-2.365l2.602-1.5 2.607 1.5v2.999l-2.597 1.5-2.607-1.5z"
    />
  </svg>
  <!-- Gemini logo (simple star) -->
  <svg v-else-if="platform === 'gemini'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M12 2l1.89 7.2L21 12l-7.11 2.8L12 22l-1.89-7.2L3 12l7.11-2.8L12 2z" />
  </svg>
  <!-- Antigravity logo (cloud) -->
  <svg v-else-if="platform === 'antigravity'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M19.35 10.04C18.67 6.59 15.64 4 12 4 9.11 4 6.6 5.64 5.35 8.04 2.34 8.36 0 10.91 0 14c0 3.31 2.69 6 6 6h13c2.76 0 5-2.24 5-5 0-2.64-2.05-4.78-4.65-4.96z" />
  </svg>
  <!-- Grok / xAI logo mark (stylized angular X) -->
  <svg v-else-if="platform === 'grok'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path
      d="M9.27 15.29l7.978-5.897c.391-.29.95-.177 1.137.272.98 2.369.542 5.215-1.41 7.169-1.951 1.954-4.667 2.382-7.149 1.406l-2.711 1.257c3.889 2.661 8.611 2.003 11.562-.953 2.341-2.344 3.066-5.539 2.388-8.42l.006.007c-.983-4.232.242-5.924 2.75-9.383.06-.082.12-.164.179-.248l-3.301 3.305v-.01L9.267 15.292M7.623 16.723c-2.792-2.67-2.31-6.801.071-9.184 1.761-1.763 4.647-2.483 7.166-1.425l2.705-1.25a7.808 7.808 0 00-1.829-1A8.975 8.975 0 005.984 5.83c-2.533 2.536-3.33 6.436-1.962 9.764 1.022 2.487-.653 4.246-2.34 6.022-.599.63-1.199 1.259-1.682 1.925l7.62-6.815"
    />
  </svg>
  <!-- Jimeng logo mark (spark in an orbit) -->
  <svg v-else-if="platform === 'jimeng'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M12 2.75l1.68 5.22 5.15-1.82-2.94 4.64 4.66 2.88-5.47.38.44 5.46L12 15.32l-3.52 4.19.44-5.46-5.47-.38 4.66-2.88-2.94-4.64 5.15 1.82L12 2.75z" />
    <path d="M4.6 18.35c3.18 2.24 8.24 2.4 12.15.38 2.54-1.31 4.02-3.3 3.88-5.1.79 2.35-.83 5.15-4.02 6.8-4.25 2.2-9.76 1.94-12.76-.52-1.55-1.27-2.06-2.88-1.53-4.37.22 1.03.99 2.01 2.28 2.81z" opacity=".55" />
  </svg>
  <!-- Doubao logo mark (paired speech forms) -->
  <svg v-else-if="platform === 'doubao'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M7 4.5A4.5 4.5 0 0 0 7 13h3.5V9.5H7a1 1 0 1 1 0-2h4V4.5H7z" />
    <path d="M17 11A4.5 4.5 0 0 0 17 20h-3.5v-3.5H17a1 1 0 1 0 0-2h-4V11h4z" />
  </svg>
  <!-- Qwen logo mark (layered chat bubble) -->
  <svg v-else-if="platform === 'qwen'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M5 4h14a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-6.2l-3.8 3v-3H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zm2 4v2h10V8H7zm0 4v2h6v-2H7z" />
  </svg>
  <!-- Kimi logo mark (crescent) -->
  <svg v-else-if="platform === 'kimi'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M15.9 3.4a8.7 8.7 0 1 0 4.7 15.9A9.7 9.7 0 1 1 15.9 3.4z" />
    <path d="M17.5 5.1l.7 1.7 1.7.7-1.7.7-.7 1.7-.7-1.7-1.7-.7 1.7-.7.7-1.7z" />
  </svg>
  <!-- DeepSeek logo mark (abstract compass) -->
  <svg v-else-if="platform === 'deepseek'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M12 2.5l2.3 6.3L20.5 12l-6.2 3.2L12 21.5l-2.3-6.3L3.5 12l6.2-3.2L12 2.5zm0 5.6L11 11l-3 1 3 1 1 3 1-3 3-1-3-1-1-3z" />
  </svg>
  <!-- Midjourney logo mark (image frame with sparkle) -->
  <svg v-else-if="platform === 'midjourney'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zm0 2v9.2l3.2-3.2a1 1 0 0 1 1.4 0l2.2 2.2 3.6-4.6a1 1 0 0 1 1.58.02L19 12.3V6H5zm0 12h14v-2.38l-2.86-3.78-3.42 4.38a1 1 0 0 1-1.5.08L8.9 13.98 5 17.88V18z" />
    <path d="M9.7 7.2l.45 1.05 1.05.45-1.05.45-.45 1.05-.45-1.05-1.05-.45 1.05-.45.45-1.05zm6.3-1.1.7 1.7 1.7.7-1.7.7-.7 1.7-.7-1.7-1.7-.7 1.7-.7.7-1.7z" />
  </svg>
  <!-- K-Ling logo mark (play button in a frame) -->
  <svg v-else-if="platform === 'kling'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M5 4.5A2.5 2.5 0 0 0 2.5 7v10A2.5 2.5 0 0 0 5 19.5h14a2.5 2.5 0 0 0 2.5-2.5V7A2.5 2.5 0 0 0 19 4.5H5zm5.1 3.9 5.35 3.1a.58.58 0 0 1 0 1l-5.35 3.1A.58.58 0 0 1 9.25 15V9a.58.58 0 0 1 .85-.6z" />
  </svg>
  <!-- Happy-Hourse logo mark (film strip) -->
  <svg v-else-if="platform === 'happyhourse'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M5 3.5h14A2.5 2.5 0 0 1 21.5 6v12a2.5 2.5 0 0 1-2.5 2.5H5A2.5 2.5 0 0 1 2.5 18V6A2.5 2.5 0 0 1 5 3.5zm1 3v2h2v-2H6zm10 0v2h2v-2h-2zM6 11v2h2v-2H6zm10 0v2h2v-2h-2zM6 15.5v2h2v-2H6zm10 0v2h2v-2h-2zM10 8.8v6.4l4.7-3.2L10 8.8z" />
  </svg>
  <!-- Seedance logo mark (radiating seed) -->
	<svg v-else-if="platform === 'seedance' || platform === 'ctmo-seedance' || platform === 'xingapi-seedance' || platform === 'jijiu-seedance' || platform === 'miaowu-seedance' || platform === 'paisio-seedance' || platform === 'apophis-seedance' || platform === 'xsn-seedance' || platform === 'fengyue-seedance' || platform === 'hongpei-seedance' || platform === 'vshi-seedance' || platform === 'huahuo-seedance' || platform === 'zexi-seedance' || platform === 'xm-seedance' || platform === 'naiwa-seedance' || platform === 'v6k-seedance' || platform === 'fox-seedance' || platform === 'shuikule-seedance' || platform === 'jyy-seedance' || platform === 'even-seedance' || platform === 'drama-seedance' || platform === 'mai-token-seedance' || platform === 'seedance-hub' || platform === 'guangying' || platform === 'opone'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M12 2.5c1.3 2.42 2.05 4.45 2.05 6.05A2.05 2.05 0 1 1 9.95 8.55C9.95 6.95 10.7 4.92 12 2.5zm0 10.05a4.95 4.95 0 1 1 0 9.9 4.95 4.95 0 0 1 0-9.9zm0 2a2.95 2.95 0 1 0 0 5.9 2.95 2.95 0 0 0 0-5.9z" />
    <path d="M3.1 9.2c2.7-.5 4.85-.35 6.05.3l-1 1.72c-.73-.4-2.28-.52-4.68-.08L3.1 9.2zm17.8 0-.37 1.94c-2.4-.44-3.95-.32-4.68.08l-1-1.72c1.2-.65 3.35-.8 6.05-.3z" />
  </svg>
  <!-- MiniMax Speech logo mark (speaker) -->
  <svg v-else-if="platform === 'minimax-speech'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M4 9.5v5h3.2l4.3 3.6V5.9L7.2 9.5H4z" />
    <path d="M15.2 8.2a1 1 0 0 1 1.4 0 5.4 5.4 0 0 1 0 7.6 1 1 0 1 1-1.4-1.4 3.4 3.4 0 0 0 0-4.8 1 1 0 0 1 0-1.4z" />
    <path d="M18 5.4a1 1 0 0 1 1.4 0 9.4 9.4 0 0 1 0 13.2 1 1 0 1 1-1.4-1.4 7.4 7.4 0 0 0 0-10.4A1 1 0 0 1 18 5.4z" />
  </svg>
  <svg v-else-if="platform === 'qwen-tts'" :class="sizeClass" viewBox="0 0 24 24" fill="currentColor">
    <path d="M4 9.5v5h3.2l4.3 3.6V5.9L7.2 9.5H4z" />
    <path d="M15 9.2a1 1 0 0 1 1.4 0 4 4 0 0 1 0 5.6 1 1 0 1 1-1.4-1.4 2 2 0 0 0 0-2.8 1 1 0 0 1 0-1.4z" />
    <path d="M18 6.2a1 1 0 0 1 1.4 0 8.2 8.2 0 0 1 0 11.6 1 1 0 0 1-1.4-1.4 6.2 6.2 0 0 0 0-8.8 1 1 0 0 1 0-1.4z" />
  </svg>
  <!-- Video platform logo mark (play button in a frame) -->
  <svg
    v-else-if="
      platform === 'bytedance' ||
      platform === 'wan3' ||
      platform === 'kyy-wan' ||
      platform === 'minimax-h3' ||
      platform === 'minimax-h3-compshare' ||
      platform === '88api-video' ||
      platform === 'pixverse-v6' ||
      platform === 'grok-imagine-video' ||
      platform === 'kuaishou'
    "
    :class="sizeClass"
    viewBox="0 0 24 24"
    fill="currentColor"
  >
    <path d="M5 4.5A2.5 2.5 0 0 0 2.5 7v10A2.5 2.5 0 0 0 5 19.5h14a2.5 2.5 0 0 0 2.5-2.5V7A2.5 2.5 0 0 0 19 4.5H5zm5.1 3.9 5.35 3.1a.58.58 0 0 1 0 1l-5.35 3.1A.58.58 0 0 1 9.25 15V9a.58.58 0 0 1 .85-.6z" />
  </svg>
  <!-- Fallback: generic platform icon -->
  <svg v-else :class="sizeClass" fill="currentColor" viewBox="0 0 24 24">
    <path
      d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1 17.93c-3.95-.49-7-3.85-7-7.93 0-.62.08-1.21.21-1.79L9 15v1c0 1.1.9 2 2 2v1.93zm6.9-2.54c-.26-.81-1-1.39-1.9-1.39h-1v-3c0-.55-.45-1-1-1H8v-2h2c.55 0 1-.45 1-1V7h2c1.1 0 2-.9 2-2v-.41c2.93 1.19 5 4.06 5 7.41 0 2.08-.8 3.97-2.1 5.39z"
    />
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { AccountPlatform } from '@/types'

interface Props {
  platform?: AccountPlatform
  size?: 'xs' | 'sm' | 'md' | 'lg'
}

const props = withDefaults(defineProps<Props>(), {
  size: 'sm'
})

const sizeClass = computed(() => {
  const sizes = {
    xs: 'w-3 h-3',
    sm: 'w-3.5 h-3.5',
    md: 'w-4 h-4',
    lg: 'w-5 h-5'
  }
  return sizes[props.size] + ' flex-shrink-0'
})
</script>
