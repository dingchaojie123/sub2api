<template>
  <BaseDialog
    :show="show"
    :title="t('admin.users.organizations.title')"
    width="wide"
    :close-on-click-outside="true"
    @close="$emit('close')"
  >
    <div v-if="user" class="space-y-4">
      <!-- 用户信息 + 个人余额（方便和团队额度对照） -->
      <div class="flex items-center gap-3 rounded-xl bg-gray-50 p-4 dark:bg-dark-700">
        <div class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-full bg-primary-100 dark:bg-primary-900/30">
          <span class="text-lg font-medium text-primary-700 dark:text-primary-300">
            {{ user.email.charAt(0).toUpperCase() }}
          </span>
        </div>
        <div class="min-w-0 flex-1">
          <p class="truncate font-medium text-gray-900 dark:text-white">{{ user.email }}</p>
          <p v-if="user.username" class="truncate text-xs text-gray-500 dark:text-dark-400">{{ user.username }}</p>
        </div>
        <div class="flex-shrink-0 text-right">
          <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.users.organizations.personalBalance') }}</p>
          <p class="text-xl font-bold text-gray-900 dark:text-white">{{ money(user.balance) }}</p>
        </div>
      </div>

      <div v-if="loading" class="flex justify-center py-10">
        <div class="h-8 w-8 animate-spin rounded-full border-b-2 border-primary-600"></div>
      </div>

      <div v-else-if="error" class="py-10 text-center text-sm text-red-600 dark:text-red-400">
        {{ t('admin.users.organizations.loadFailed') }}
      </div>

      <div v-else-if="items.length === 0" class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">
        {{ t('admin.users.organizations.empty') }}
      </div>

      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-sm">
          <thead>
            <tr class="border-b border-gray-200 text-xs text-gray-500 dark:border-dark-600 dark:text-dark-400">
              <th class="py-2 pr-3 font-medium">{{ t('admin.users.organizations.team') }}</th>
              <th class="py-2 pr-3 font-medium">{{ t('admin.users.organizations.role') }}</th>
              <th class="py-2 pr-3 text-right font-medium">{{ t('admin.users.organizations.availableQuota') }}</th>
              <th class="py-2 pr-3 text-right font-medium">{{ t('admin.users.organizations.frozenQuota') }}</th>
              <th class="py-2 pr-3 text-right font-medium">{{ t('admin.users.organizations.seats') }}</th>
              <th class="py-2 font-medium">{{ t('admin.users.organizations.joinedAt') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in items"
              :key="item.organization_id"
              class="border-b border-gray-100 text-gray-900 dark:border-dark-700 dark:text-white"
            >
              <td class="py-2.5 pr-3">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="font-medium">{{ item.name }}</span>
                  <span class="text-xs text-gray-400 dark:text-dark-500">#{{ item.organization_id }}</span>
                  <span
                    v-if="item.organization_status !== 'active'"
                    class="rounded bg-rose-100 px-1.5 py-0.5 text-[10px] font-medium text-rose-600 dark:bg-rose-500/20 dark:text-rose-400"
                  >
                    {{ t('admin.users.organizations.organizationInactive') }}
                  </span>
                  <span
                    v-if="item.member_status !== 'active'"
                    class="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-medium text-amber-700 dark:bg-amber-500/20 dark:text-amber-400"
                  >
                    {{ t('admin.users.organizations.memberDisabled') }}
                  </span>
                </div>
              </td>
              <td class="py-2.5 pr-3">{{ roleLabel(item.role) }}</td>
              <td class="py-2.5 pr-3 text-right font-semibold tabular-nums">{{ money(item.display_balance) }}</td>
              <td class="py-2.5 pr-3 text-right tabular-nums text-gray-600 dark:text-dark-300">{{ money(item.frozen_display_balance) }}</td>
              <td class="py-2.5 pr-3 text-right tabular-nums text-gray-600 dark:text-dark-300">{{ item.seat_used }} / {{ item.seat_limit }}</td>
              <td class="py-2.5 text-xs text-gray-500 dark:text-dark-400">{{ formatDateTime(item.joined_at) }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <p class="text-xs text-gray-400 dark:text-dark-500">{{ t('admin.users.organizations.hint') }}</p>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { UserOrganizationItem } from '@/api/admin/users'
import { formatDateTime } from '@/utils/format'
import type { AdminUser } from '@/types'
import BaseDialog from '@/components/common/BaseDialog.vue'

const props = defineProps<{ show: boolean; user: AdminUser | null }>()
defineEmits<{ (e: 'close'): void }>()
const { t } = useI18n()

const items = ref<UserOrganizationItem[]>([])
const loading = ref(false)
const error = ref(false)

const money = (value: number | null | undefined) => (Number(value) || 0).toFixed(2)

const roleLabel = (role: string) => {
  const key = `admin.users.organizations.roles.${role}`
  const label = t(key)
  return label === key ? role : label
}

// 快速切换用户时，只采用最后一次请求的结果
let requestSeq = 0

const load = async () => {
  if (!props.user) return
  const seq = ++requestSeq
  loading.value = true
  error.value = false
  items.value = []
  try {
    const res = await adminAPI.users.getUserOrganizations(props.user.id)
    if (seq !== requestSeq) return
    items.value = res || []
  } catch (e) {
    if (seq !== requestSeq) return
    console.error('Failed to load user organizations:', e)
    error.value = true
  } finally {
    if (seq === requestSeq) loading.value = false
  }
}

watch(
  () => props.show,
  (visible) => {
    if (visible) void load()
  }
)
</script>
