<script setup lang="ts">
import { storeToRefs } from 'pinia'
import { useSettingsStore } from '~/stores/settings'
import { systemService } from '~/services/system'

const settings = useSettingsStore()
const toast = useToast()

const {
  systemInfo,
  passwordForm,
  telegramForm,
  loadingSystemInfo,
  loadingNotifications,
  savingNotifications,
  changingPassword
} = storeToRefs(settings)

const tab = ref('system')
const tabs = [
  { label: '系统', value: 'system', icon: 'i-lucide-info' },
  { label: '通知', value: 'notify', icon: 'i-lucide-bell' },
  { label: '安全', value: 'security', icon: 'i-lucide-shield' }
]

async function saveNotifications() {
  const result = await settings.saveNotificationsFromForms()
  toast.add(
    result?.ok === false
      ? { title: '保存失败', description: String(result?.error?.message ?? ''), color: 'error' }
      : { title: '通知设置已保存', color: 'success' }
  )
}

const testingTelegram = ref(false)
async function testTelegram() {
  testingTelegram.value = true
  try {
    const result = await systemService.testTelegram(settings.buildNotificationsPayload())
    toast.add(result.ok
      ? { title: '测试消息已发送，配置未保存', color: 'success' }
      : { title: '发送测试失败', description: result.error.message, color: 'error' })
  } finally {
    testingTelegram.value = false
  }
}

async function changePassword() {
  const result = await settings.changePasswordFromForm()
  if (result?.ok === false) {
    toast.add({ title: '修改失败', description: String(result?.error?.message ?? ''), color: 'error' })
    return
  }
  toast.add({ title: '密码已修改', color: 'success' })
  settings.resetPasswordForm()
}

const infoItems = computed(() => [
  { label: '版本', value: systemInfo.value?.version },
  { label: '构建时间', value: systemInfo.value?.build_time },
  { label: 'Go 版本', value: systemInfo.value?.go_version },
  { label: '运行平台', value: systemInfo.value?.platform },
  { label: '运行时长', value: systemInfo.value?.uptime },
  { label: '部署方式', value: systemInfo.value?.deploy_mode }
].filter(i => i.value))

onMounted(() => {
  void settings.fetchSystemInfo()
  void settings.fetchNotifications()
})
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader title="设置" description="系统信息、通知渠道与账户安全" />

    <UTabs v-model="tab" :items="tabs" :content="false" class="mb-5" />

    <!-- 系统信息 -->
    <div v-if="tab === 'system'">
      <div class="flex items-center justify-between gap-4 mb-3">
        <h2 class="text-sm font-semibold">系统信息</h2>
        <UButton
          icon="i-lucide-refresh-cw"
          color="neutral"
          variant="outline"
          size="sm"
          :loading="loadingSystemInfo"
          @click="settings.fetchSystemInfo()"
        />
      </div>

      <dl class="tile grid divide-y divide-default sm:grid-cols-2 sm:divide-x">
        <div v-for="i in infoItems" :key="i.label" class="flex flex-col gap-1 px-4 py-3">
          <dt class="text-xs uppercase tracking-wide text-dimmed">{{ i.label }}</dt>
          <dd class="text-sm font-mono break-all">{{ i.value }}</dd>
        </div>
      </dl>

      <div v-if="!infoItems.length" class="tile">
        <EmptyState icon="i-lucide-info" title="暂无系统信息" />
      </div>

    </div>

    <!-- 通知 -->
    <template v-else-if="tab === 'notify'">
      <div>
        <div class="flex items-center justify-between gap-4 mb-3">
          <div>
            <h2 class="text-sm font-semibold">通知渠道</h2>
            <p class="text-xs text-muted mt-0.5">短信到达、设备异常等事件的推送方式</p>
          </div>
          <UButton
            icon="i-lucide-save"
            size="sm"
            label="保存"
            :loading="savingNotifications"
            @click="saveNotifications"
          />
        </div>
        <div class="tile px-4">

        <div v-if="loadingNotifications" class="flex flex-col gap-4">
          <USkeleton v-for="i in 4" :key="i" class="h-20 w-full" />
        </div>

        <div v-else class="flex flex-col gap-3 py-4">
              <USwitch v-model="telegramForm.enabled" label="启用 Telegram 通知" />
              <UFormField label="Bot Token">
                <UInput v-model="telegramForm.bot_token" type="password" class="w-full" />
              </UFormField>
              <div class="grid gap-3 sm:grid-cols-2">
                <UFormField label="Chat ID" help="接收通知的会话">
                  <UInputNumber v-model="telegramForm.chat_id" class="w-full" />
                </UFormField>
                <UFormField label="Admin ID" help="群聊仅此用户可执行命令；留空时群聊只收通知，私聊本人可用。">
                  <UInputNumber v-model="telegramForm.admin_id" class="w-full" />
                </UFormField>
              </div>
              <UFormField label="API 地址" help="留空用官方 api.telegram.org；自建反代时填写">
                <UInput v-model="telegramForm.base_url" placeholder="https://api.telegram.org" class="w-full" />
              </UFormField>
              <UFormField label="代理" help="形如 socks5://127.0.0.1:1080，留空直连">
                <UInput v-model="telegramForm.proxy" class="w-full font-mono" />
              </UFormField>
              <div>
                <UButton label="发送测试消息" icon="i-lucide-send" variant="soft" :loading="testingTelegram"
                  :disabled="!telegramForm.bot_token.trim() || !telegramForm.chat_id" @click="testTelegram" />
                <p class="text-xs text-muted mt-1">使用当前表单发送一条消息，不保存配置，也不必先启用通知。</p>
              </div>
          </div>
        </div>
      </div>
    </template>

    <!-- 安全 -->
    <div v-else>
      <h2 class="text-sm font-semibold mb-3">修改密码</h2>
      <form class="tile flex flex-col gap-4 max-w-md p-4" @submit.prevent="changePassword">
        <UFormField label="当前密码">
          <UInput
            v-model="passwordForm.old_password"
            type="password"
            autocomplete="current-password"
            class="w-full"
          />
        </UFormField>
        <UFormField label="新密码">
          <UInput
            v-model="passwordForm.new_password"
            type="password"
            autocomplete="new-password"
            class="w-full"
          />
        </UFormField>
        <UFormField label="确认新密码">
          <UInput
            v-model="passwordForm.confirm_password"
            type="password"
            autocomplete="new-password"
            class="w-full"
          />
        </UFormField>
        <div>
          <UButton type="submit" label="修改密码" :loading="changingPassword" />
        </div>
      </form>
    </div>
  </div>
</template>
