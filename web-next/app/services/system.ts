import { api } from '~/stores/auth'
import { callService } from './http'

export type DocsLinks = {
  swagger_ui: string
  openapi_yaml: string
  openapi_json: string
}

export type SystemInfo = {
  version: string
  build_time: string
  config: string
  docs: DocsLinks
}

export type TelegramSettings = {
  enabled: boolean
  bot_token: string
  chat_id: number | null
  admin_id: number | null
  base_url: string
  proxy: string
}

export type NotificationsSettingsResponse = {
  telegram?: Partial<TelegramSettings>
}

export type SaveNotificationsPayload = {
  telegram: {
    enabled: boolean
    bot_token: string
    chat_id: number
    admin_id: number
    base_url: string
    proxy: string
  }
}

export type SaveNotificationsResponse = {
  applied?: boolean
  warning?: string
}

export const systemService = {
  getInfo() {
    return callService(async () => {
      const res = await api.get('/system/info')
      return res.data as SystemInfo
    })
  },
  changePassword(payload: { old_password: string; new_password: string; confirm_password: string }) {
    return callService(async () => {
      await api.post('/settings/password', payload)
      return true
    })
  },
  getNotifications() {
    return callService(async () => {
      const res = await api.get('/settings/notifications')
      return (res.data || {}) as NotificationsSettingsResponse
    })
  },
  testTelegram(payload: SaveNotificationsPayload) {
    return callService(async () => {
      await api.post('/settings/notifications/telegram/test', payload, { timeout: 15000 })
      return true
    })
  },
  saveNotifications(payload: SaveNotificationsPayload) {
    return callService(async () => {
      const res = await api.put<SaveNotificationsResponse>('/settings/notifications', payload)
      return {
        applied: res.data?.applied,
        warning: res.data?.warning
      }
    })
  },
}
