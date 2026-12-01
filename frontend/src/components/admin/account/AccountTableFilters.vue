<template>
  <div class="flex flex-wrap items-center gap-3">
    <SearchInput
      :model-value="searchQuery"
      :placeholder="t('admin.accounts.searchAccounts')"
      class="w-full sm:w-64"
      @update:model-value="$emit('update:searchQuery', $event)"
      @search="$emit('change')"
    />
    <Select :model-value="filters.platform" class="w-40" :options="pOpts" @update:model-value="updatePlatform" @change="$emit('change')" />
    <Select :model-value="filters.type" class="w-40" :options="tOpts" @update:model-value="updateType" @change="$emit('change')" />
    <Select :model-value="filters.status" class="w-40" :options="sOpts" @update:model-value="updateStatus" @change="$emit('change')" />
    <Select :model-value="filters.privacy_mode" class="w-40" :options="privacyOpts" @update:model-value="updatePrivacyMode" @change="$emit('change')" />
    <Select :model-value="filters.group" class="w-40" :options="gOpts" @update:model-value="updateGroup" @change="$emit('change')" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'; import { useI18n } from 'vue-i18n'; import Select from '@/components/common/Select.vue'; import SearchInput from '@/components/common/SearchInput.vue'
import type { AdminGroup } from '@/types'
const props = defineProps<{ searchQuery: string; filters: Record<string, any>; groups?: AdminGroup[] }>()
const emit = defineEmits(['update:searchQuery', 'update:filters', 'change']); const { t } = useI18n()
const updatePlatform = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, platform: value }) }
const updateType = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, type: value }) }
const updateStatus = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, status: value }) }
const updatePrivacyMode = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, privacy_mode: value }) }
const updateGroup = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, group: value }) }
const pOpts = computed(() => [
  { value: '', label: t('admin.accounts.allPlatforms') },
  { value: 'anthropic', label: 'Anthropic' },
  { value: 'openai', label: 'OpenAI' },
  { value: 'gemini', label: 'Gemini' },
  { value: 'antigravity', label: 'Antigravity' },
  { value: 'grok', label: 'Grok' },
  { value: 'jimeng', label: '即梦' },
  { value: 'doubao', label: t('admin.accounts.platforms.doubao') },
  { value: 'qwen', label: t('admin.accounts.platforms.qwen') },
  { value: 'kimi', label: t('admin.accounts.platforms.kimi') },
  { value: 'deepseek', label: t('admin.accounts.platforms.deepseek') },
  { value: 'midjourney', label: t('admin.accounts.platforms.midjourney') },
  { value: 'kling', label: t('admin.accounts.platforms.kling') },
  { value: 'happyhourse', label: t('admin.accounts.platforms.happyhourse') },
  { value: 'seedance', label: t('admin.accounts.platforms.seedance') },
  { value: 'ctmo-seedance', label: t('admin.accounts.platforms.ctmo-seedance') },
	{ value: 'xingapi-seedance', label: t('admin.accounts.platforms.xingapi-seedance') },
	{ value: 'jijiu-seedance', label: t('admin.accounts.platforms.jijiu-seedance') },
	{ value: 'miaowu-seedance', label: t('admin.accounts.platforms.miaowu-seedance') },
	{ value: 'paisio-seedance', label: t('admin.accounts.platforms.paisio-seedance') },
	{ value: 'apophis-seedance', label: t('admin.accounts.platforms.apophis-seedance') },
	{ value: 'xsn-seedance', label: t('admin.accounts.platforms.xsn-seedance') },
	{ value: 'fengyue-seedance', label: t('admin.accounts.platforms.fengyue-seedance') },
	{ value: 'hongpei-seedance', label: t('admin.accounts.platforms.hongpei-seedance') },
	{ value: 'vshi-seedance', label: t('admin.accounts.platforms.vshi-seedance') },
	{ value: 'huahuo-seedance', label: t('admin.accounts.platforms.huahuo-seedance') },
	{ value: 'zexi-seedance', label: t('admin.accounts.platforms.zexi-seedance') },
	{ value: 'xm-seedance', label: t('admin.accounts.platforms.xm-seedance') },
	{ value: 'naiwa-seedance', label: t('admin.accounts.platforms.naiwa-seedance') },
	{ value: 'v6k-seedance', label: t('admin.accounts.platforms.v6k-seedance') },
	{ value: 'fox-seedance', label: t('admin.accounts.platforms.fox-seedance') },
	{ value: 'shuikule-seedance', label: t('admin.accounts.platforms.shuikule-seedance') },
	{ value: 'jyy-seedance', label: t('admin.accounts.platforms.jyy-seedance') },
	{ value: 'even-seedance', label: t('admin.accounts.platforms.even-seedance') },
	{ value: 'drama-seedance', label: t('admin.accounts.platforms.drama-seedance') },
  { value: 'guangying', label: t('admin.accounts.platforms.guangying') },
  { value: 'opone', label: t('admin.accounts.platforms.opone') },
  { value: 'mai-token-seedance', label: t('admin.accounts.platforms.mai-token-seedance') },
  { value: 'bytedance', label: t('admin.accounts.platforms.bytedance') },
  { value: 'wan3', label: t('admin.accounts.platforms.wan3') },
  { value: 'kyy-wan', label: t('admin.accounts.platforms.kyy-wan') },
  { value: 'minimax-h3', label: t('admin.accounts.platforms.minimax-h3') },
  { value: 'minimax-h3-compshare', label: t('admin.accounts.platforms.minimax-h3-compshare') },
  { value: '88api-video', label: '88API Video' },
  { value: 'minimax-speech', label: t('admin.accounts.platforms.minimax-speech') },
  { value: 'qwen-tts', label: t('admin.accounts.platforms.qwen-tts') },
  { value: 'pixverse-v6', label: t('admin.accounts.platforms.pixverse-v6') },
  { value: 'grok-imagine-video', label: t('admin.accounts.platforms.grok-imagine-video') },
  { value: 'kuaishou', label: t('admin.accounts.platforms.kuaishou') }
])
const tOpts = computed(() => [{ value: '', label: t('admin.accounts.allTypes') }, { value: 'oauth', label: t('admin.accounts.oauthType') }, { value: 'setup-token', label: t('admin.accounts.setupToken') }, { value: 'apikey', label: t('admin.accounts.apiKey') }, { value: 'bedrock', label: 'AWS Bedrock' }])
const sOpts = computed(() => [{ value: '', label: t('admin.accounts.allStatus') }, { value: 'active', label: t('admin.accounts.status.active') }, { value: 'inactive', label: t('admin.accounts.status.inactive') }, { value: 'error', label: t('admin.accounts.status.error') }, { value: 'rate_limited', label: t('admin.accounts.status.rateLimited') }, { value: 'temp_unschedulable', label: t('admin.accounts.status.tempUnschedulable') }, { value: 'unschedulable', label: t('admin.accounts.status.unschedulable') }])
const privacyOpts = computed(() => [
  { value: '', label: t('admin.accounts.allPrivacyModes') },
  { value: '__unset__', label: t('admin.accounts.privacyUnset') },
  { value: 'training_off', label: 'Privacy' },
  { value: 'training_set_cf_blocked', label: 'CF' },
  { value: 'training_set_failed', label: 'Fail' }
])
const gOpts = computed(() => [
  { value: '', label: t('admin.accounts.allGroups') },
  { value: 'ungrouped', label: t('admin.accounts.ungroupedGroup') },
  ...(props.groups || []).map(g => ({ value: String(g.id), label: g.name }))
])
</script>
