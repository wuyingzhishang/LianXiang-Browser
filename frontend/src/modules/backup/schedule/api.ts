export interface ScheduledBackupSettings {
  encrypted: boolean
  passwordConfigured: boolean
  enabled: boolean
  dailyTime: string
  authConfigured: boolean
  tokenConfigured: boolean
  status: 'never' | 'running' | 'success' | 'skipped' | 'failed'
  lastRunAt: string
  lastSuccessAt: string
  lastError: string
  lastRemoteName: string
  recentBackupTimes: string[]
}

export interface ScheduledBackupDraft {
  encrypted: boolean
  backupPassword: string
  enabled: boolean
  dailyTime: string
}

export const defaultScheduledBackupSettings: ScheduledBackupSettings = {
  encrypted: false,
  passwordConfigured: false,
  enabled: false,
  dailyTime: '02:00',
  authConfigured: false,
  tokenConfigured: false,
  status: 'never',
  lastRunAt: '',
  lastSuccessAt: '',
  lastError: '',
  lastRemoteName: '',
  recentBackupTimes: [],
}

import { getDesktopBindings as getBindings } from '../../../desktop'

function normalizeScheduledBackupSettings(raw: any): ScheduledBackupSettings {
  const status = typeof raw?.status === 'string' ? raw.status : defaultScheduledBackupSettings.status
  return {
    ...defaultScheduledBackupSettings,
    encrypted: raw?.encrypted === true,
    passwordConfigured: raw?.passwordConfigured === true,
    enabled: raw?.enabled === true,
    dailyTime: typeof raw?.dailyTime === 'string' && raw.dailyTime ? raw.dailyTime : defaultScheduledBackupSettings.dailyTime,
    authConfigured: raw?.authConfigured === true || raw?.tokenConfigured === true,
    tokenConfigured: raw?.tokenConfigured === true,
    status: ['never', 'running', 'success', 'skipped', 'failed'].includes(status) ? status as ScheduledBackupSettings['status'] : 'never',
    lastRunAt: typeof raw?.lastRunAt === 'string' ? raw.lastRunAt : '',
    lastSuccessAt: typeof raw?.lastSuccessAt === 'string' ? raw.lastSuccessAt : '',
    lastError: typeof raw?.lastError === 'string' ? raw.lastError : '',
    lastRemoteName: typeof raw?.lastRemoteName === 'string' ? raw.lastRemoteName : '',
    recentBackupTimes: Array.isArray(raw?.recentBackupTimes)
      ? (raw.recentBackupTimes as unknown[])
        .filter((item): item is string => typeof item === 'string')
        .map(item => item.trim())
        .filter(Boolean)
        .slice(0, 3)
      : [],
  }
}

export async function fetchScheduledBackupSettings(): Promise<ScheduledBackupSettings> {
  const bindings: any = await getBindings()
  if (!bindings?.BackupScheduledGetSettings) {
    return defaultScheduledBackupSettings
  }
  return normalizeScheduledBackupSettings(await bindings.BackupScheduledGetSettings())
}

export async function saveScheduledBackupSettings(draft: ScheduledBackupDraft): Promise<ScheduledBackupSettings> {
  const bindings: any = await getBindings()
  if (!bindings?.BackupScheduledSaveSettings) {
    throw new Error('当前环境不支持定时备份设置')
  }
  return normalizeScheduledBackupSettings(await bindings.BackupScheduledSaveSettings({
    encrypted: String(draft.encrypted),
    backupPassword: draft.encrypted ? draft.backupPassword : '',
    enabled: String(draft.enabled),
    dailyTime: draft.dailyTime.trim(),
  }))
}
