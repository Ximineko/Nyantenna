import { defineStore } from 'pinia'
import { ref } from 'vue'
import type { AppError } from '~/types/domain'
import {
  systemService,
  type NotificationsSettingsResponse,
  type SaveNotificationsPayload,
  type SaveNotificationsResponse,
  type SystemInfo
} from '~/services/system'

const DEFAULT_SYSTEM_INFO: SystemInfo = {
  version: '',
  build_time: '',
  config: '',
  docs: {
    swagger_ui: '',
    openapi_yaml: '',
    openapi_json: ''
  }
}

type PasswordForm = {
  old_password: string
  new_password: string
  confirm_password: string
}

type TelegramForm = {
  enabled: boolean
  bot_token: string
  chat_id: number | null
  admin_id: number | null
  base_url: string
  proxy: string
}

const DEFAULT_PASSWORD_FORM: PasswordForm = {
  old_password: '',
  new_password: '',
  confirm_password: ''
}

const DEFAULT_TELEGRAM_FORM: TelegramForm = {
  enabled: false,
  bot_token: '',
  chat_id: null,
  admin_id: null,
  base_url: '',
  proxy: ''
}

export const useSettingsStore = defineStore('settings', () => {
  const systemInfo = ref<SystemInfo>({ ...DEFAULT_SYSTEM_INFO })
  const notifications = ref<NotificationsSettingsResponse>({})
  const passwordForm = ref<PasswordForm>({ ...DEFAULT_PASSWORD_FORM })
  const telegramForm = ref<TelegramForm>({ ...DEFAULT_TELEGRAM_FORM })

  const loadingSystemInfo = ref(false)
  const loadingNotifications = ref(false)
  const savingNotifications = ref(false)
  const changingPassword = ref(false)

  const error = ref<AppError | null>(null)

  async function fetchSystemInfo() {
    loadingSystemInfo.value = true
    const result = await systemService.getInfo()
    if (result.ok) {
      systemInfo.value = result.data
      error.value = null
    } else {
      error.value = result.error
    }
    loadingSystemInfo.value = false
    return result
  }

  async function fetchNotifications() {
    loadingNotifications.value = true
    const result = await systemService.getNotifications()
    if (result.ok) {
      notifications.value = result.data || {}
      const tg = result.data.telegram || {}
      telegramForm.value = {
        enabled: !!tg.enabled,
        bot_token: tg.bot_token || '',
        chat_id: tg.chat_id ?? null,
        admin_id: tg.admin_id ?? null,
        base_url: tg.base_url || '',
        proxy: tg.proxy || ''
      }
      error.value = null
    } else {
      error.value = result.error
    }
    loadingNotifications.value = false
    return result
  }

  async function saveNotifications(payload: SaveNotificationsPayload) {
    savingNotifications.value = true
    const result = await systemService.saveNotifications(payload)
    if (!result.ok) {
      error.value = result.error
    }
    savingNotifications.value = false
    return result as { ok: true; data: SaveNotificationsResponse } | { ok: false; error: AppError }
  }

  function buildNotificationsPayload(): SaveNotificationsPayload {
    return {
      telegram: {
        enabled: !!telegramForm.value.enabled,
        bot_token: telegramForm.value.bot_token || '',
        chat_id: telegramForm.value.chat_id ? Number(telegramForm.value.chat_id) : 0,
        admin_id: telegramForm.value.admin_id ? Number(telegramForm.value.admin_id) : 0,
        base_url: telegramForm.value.base_url || '',
        proxy: telegramForm.value.proxy || ''
      },
    }
  }

  async function saveNotificationsFromForms() {
    return saveNotifications(buildNotificationsPayload())
  }

  async function changePassword(payload: { old_password: string; new_password: string; confirm_password: string }) {
    changingPassword.value = true
    const result = await systemService.changePassword(payload)
    if (!result.ok) {
      error.value = result.error
    }
    changingPassword.value = false
    return result
  }

  async function changePasswordFromForm() {
    return changePassword(passwordForm.value)
  }

  function resetPasswordForm() {
    passwordForm.value = { ...DEFAULT_PASSWORD_FORM }
  }

  return {
    systemInfo,
    notifications,
    passwordForm,
    telegramForm,
    loadingSystemInfo,
    loadingNotifications,
    savingNotifications,
    changingPassword,
    error,
    fetchSystemInfo,
    fetchNotifications,
    saveNotifications,
    saveNotificationsFromForms,
    buildNotificationsPayload,
    changePassword,
    changePasswordFromForm,
    resetPasswordForm
  }
})
