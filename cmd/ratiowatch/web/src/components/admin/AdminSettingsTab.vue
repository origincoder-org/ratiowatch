<script setup lang="ts">
import { Lock, RefreshCw, Save } from 'lucide-vue-next'
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getAdminSettings,
  updateAdminSettingsGroup,
  type AdminSettingField,
  type AdminSettingGroup,
} from '@/api/admin'
import {
  ADMIN_SETTING_GROUP_ORDER,
  ADMIN_SETTING_INT_RANGES,
  ADMIN_SETTING_TOGGLE_GROUPS,
  AdminSettingGroupName,
  isIntInRange,
  isValidProxyUrl,
  isValidSiteUrl,
  isValidTurnstileKey,
} from '@/config/admin'
import { useToast } from '@/stores/toast'

const { t, te } = useI18n()
const toast = useToast()

const groups = ref<AdminSettingGroup[]>([])
const loading = ref(true)
const loadFailed = ref(false)
const savingGroup = ref<string | null>(null)

// Per-field form draft values keyed by field.id (按完整键 field.id 保存各字段草稿值)
const textDrafts = reactive<Record<string, string | number>>({})
const boolDrafts = reactive<Record<string, boolean>>({})

function draftText(fieldId: string): string {
  return String(textDrafts[fieldId] ?? '').trim()
}

function onNumericInput(fieldId: string, event: Event) {
  textDrafts[fieldId] = (event.target as HTMLInputElement).value
}

let fetchSeq = 0

function sortGroups(list: AdminSettingGroup[]): AdminSettingGroup[] {
  const rank = new Map<string, number>(ADMIN_SETTING_GROUP_ORDER.map((name, idx) => [name, idx]))
  return [...list].sort((a, b) => {
    const ra = rank.get(a.name) ?? 999
    const rb = rank.get(b.name) ?? 999
    if (ra !== rb) return ra - rb
    return a.name.localeCompare(b.name)
  })
}

function syncGroupDrafts(group: AdminSettingGroup) {
  for (const field of group.fields ?? []) {
    if (field.immutable) continue
    if (field.type === 'bool') {
      const raw = field.value !== '' ? field.value : field.default_value
      boolDrafts[field.id] = raw === 'true'
      continue
    }
    if (field.secret) {
      // Never prefill secret inputs; empty submit keeps existing encrypted value
      // (密文字段不回填输入框，留空提交以保留库中已有密文)
      textDrafts[field.id] = ''
      continue
    }
    textDrafts[field.id] =
      field.value !== '' ? field.value : field.type === 'int' ? (field.default_value ?? '') : ''
  }
}

async function loadSettings(showRefreshedToast = false) {
  const seq = ++fetchSeq
  loading.value = true
  loadFailed.value = false
  try {
    const resp = await getAdminSettings()
    if (seq !== fetchSeq) return
    const ordered = sortGroups(resp.groups ?? [])
    groups.value = ordered
    for (const group of ordered) {
      syncGroupDrafts(group)
    }
    if (showRefreshedToast) {
      toast.success(t('admin.settings.refreshedToast'))
    }
  } catch (e) {
    if (seq !== fetchSeq) return
    loadFailed.value = groups.value.length === 0
    toast.error(e)
  } finally {
    if (seq === fetchSeq) loading.value = false
  }
}

onMounted(() => {
  void loadSettings(false)
})

function hasMasterToggle(group: AdminSettingGroup): boolean {
  return (
    ADMIN_SETTING_TOGGLE_GROUPS.has(group.name) &&
    group.fields.some((field) => field.key === 'enabled' && field.type === 'bool')
  )
}

function isGroupEnabled(group: AdminSettingGroup): boolean {
  if (!hasMasterToggle(group)) return group.configured
  return Boolean(boolDrafts[`${group.name}.enabled`])
}

function isFieldDimmed(group: AdminSettingGroup, field: AdminSettingField): boolean {
  return hasMasterToggle(group) && field.key !== 'enabled' && !isGroupEnabled(group)
}

function groupTitle(group: AdminSettingGroup): string {
  const key = `admin.settings.groups.${group.name}.title`
  return te(key) ? t(key) : group.label || group.name
}

function groupNavLabel(group: AdminSettingGroup): string {
  const key = `admin.settings.groups.${group.name}.nav`
  return te(key) ? t(key) : groupTitle(group)
}

function fieldLabel(groupName: string, field: AdminSettingField): string {
  const key = `admin.settings.fields.${groupName}.${field.key}.label`
  return te(key) ? t(key) : field.label || field.key
}

function fieldHint(groupName: string, field: AdminSettingField): string {
  const key = `admin.settings.fields.${groupName}.${field.key}.hint`
  return te(key) ? t(key) : field.hint || ''
}

function fieldPlaceholder(groupName: string, field: AdminSettingField): string {
  if (field.secret && field.is_set) {
    const keepKey = `admin.settings.fields.${groupName}.${field.key}.keepPlaceholder`
    return te(keepKey) ? t(keepKey) : t('admin.settings.secretKeepPlaceholder')
  }
  const phKey = `admin.settings.fields.${groupName}.${field.key}.placeholder`
  return te(phKey) ? t(phKey) : ''
}

function inputId(field: AdminSettingField): string {
  return `admin-setting-${field.id.replace(/[^a-zA-Z0-9_-]/g, '-')}`
}

function inputType(groupName: string, field: AdminSettingField): 'url' | 'text' {
  if (
    (groupName === AdminSettingGroupName.Site &&
      (field.key === 'public_url' || field.key === 'mirror_url')) ||
    (groupName === AdminSettingGroupName.Public && field.key === 'featured_site_url')
  ) {
    return 'url'
  }
  return 'text'
}

function fieldIntRange(field: AdminSettingField) {
  return ADMIN_SETTING_INT_RANGES[field.id]
}

function scrollToGroup(groupName: string) {
  const target = document.getElementById(`admin-setting-group-${groupName}`)
  target?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

function validateGroup(group: AdminSettingGroup): string | null {
  if (group.name === AdminSettingGroupName.Site) {
    for (const field of group.fields) {
      if (field.key !== 'public_url' && field.key !== 'mirror_url') continue
      const val = draftText(field.id)
      if (!isValidSiteUrl(val)) {
        return t('admin.settings.errSiteUrlInvalid', { field: fieldLabel(group.name, field) })
      }
    }
  }

  if (group.name === AdminSettingGroupName.Turnstile) {
    const enabled = Boolean(boolDrafts['turnstile.enabled'])
    const siteKey = draftText('turnstile.site_key')
    const secretKey = draftText('turnstile.secret_key')
    const secretField = group.fields.find((f) => f.key === 'secret_key')

    if (enabled && (!siteKey || (!secretKey && !secretField?.is_set))) {
      return t('admin.settings.errTurnstileRequired')
    }
    if (siteKey && !isValidTurnstileKey(siteKey)) {
      return t('admin.settings.errTurnstileKeyInvalid', { field: 'Site Key' })
    }
    if (secretKey && !isValidTurnstileKey(secretKey)) {
      return t('admin.settings.errTurnstileKeyInvalid', { field: 'Secret Key' })
    }
  }

  if (group.name === AdminSettingGroupName.Proxy) {
    const enabled = Boolean(boolDrafts['proxy.enabled'])
    const url = draftText('proxy.url')
    const urlField = group.fields.find((f) => f.key === 'url')

    if (enabled && !url && !urlField?.is_set) {
      return t('admin.settings.errProxyRequired')
    }
    if (url && !isValidProxyUrl(url)) {
      return t('admin.settings.errProxyUrlInvalid')
    }
  }

  for (const field of group.fields) {
    if (field.immutable || field.type !== 'int') continue
    const range = fieldIntRange(field)
    if (!range) continue
    const raw = draftText(field.id)
    if (!isIntInRange(raw, range.min, range.max)) {
      return t('admin.settings.errIntRange', {
        field: fieldLabel(group.name, field),
        min: range.min,
        max: range.max,
      })
    }
  }

  return null
}

async function saveGroup(group: AdminSettingGroup) {
  if (savingGroup.value) return
  const validationError = validateGroup(group)
  if (validationError) {
    toast.error(validationError)
    return
  }

  const values: Record<string, string> = {}
  for (const field of group.fields) {
    if (field.immutable) continue
    if (field.type === 'bool') {
      values[field.key] = boolDrafts[field.id] ? 'true' : 'false'
      continue
    }
    const trimmed = draftText(field.id)
    if (field.secret) {
      // Omit blank secret keys so the server preserves existing encrypted values
      // (密文字段留空时不带该 key，确保服务端保留旧密文)
      if (trimmed) values[field.key] = trimmed
      continue
    }
    values[field.key] = trimmed
  }

  savingGroup.value = group.name
  try {
    const resp = await updateAdminSettingsGroup(group.name, values)
    const updated = resp.group
    if (updated) {
      const idx = groups.value.findIndex((g) => g.name === updated.name)
      if (idx >= 0) {
        groups.value[idx] = updated
      }
      syncGroupDrafts(updated)
    }
    toast.success(t('admin.settings.savedToast', { group: groupTitle(group) }))
  } catch (e) {
    toast.error(e)
  } finally {
    savingGroup.value = null
  }
}
</script>

<template>
  <section class="flex flex-col gap-4">
    <!-- Minimalist Info & Refresh Bar -->
    <div
      class="flex flex-wrap items-center justify-between gap-3 rounded-card border border-primary-border bg-primary-tint px-4 py-3 text-sm text-ink-secondary"
    >
      <p class="leading-relaxed">{{ t('admin.settings.infoNote') }}</p>
      <button
        type="button"
        class="btn btn-secondary btn-sm shrink-0"
        :disabled="loading || savingGroup !== null"
        :aria-label="t('admin.settings.refreshAria')"
        @click="loadSettings(true)"
      >
        <RefreshCw class="size-4 shrink-0" :class="{ 'animate-spin': loading }" aria-hidden="true" />
        <span>{{ t('admin.settings.refresh') }}</span>
      </button>
    </div>

    <!-- Lightweight Quick Anchor Pills for All 7 Groups -->
    <nav
      v-if="groups.length > 0"
      class="flex flex-wrap items-center gap-2"
      :aria-label="t('admin.settings.quickNavAria')"
    >
      <button
        v-for="group in groups"
        :key="`nav-${group.name}`"
        type="button"
        class="inline-flex min-h-10 cursor-pointer items-center gap-2 rounded-full border border-line-strong bg-surface px-3 text-sm font-semibold whitespace-nowrap text-ink-secondary transition-colors hover:border-primary hover:bg-primary-soft hover:text-primary-active focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:min-h-9"
        @click="scrollToGroup(group.name)"
      >
        <span
          class="size-2 shrink-0 rounded-full transition-colors"
          :class="isGroupEnabled(group) ? 'bg-success' : 'bg-muted/55'"
          aria-hidden="true"
        />
        <span>{{ groupNavLabel(group) }}</span>
      </button>
    </nav>

    <!-- Initial Loading State -->
    <div v-if="loading && groups.length === 0" class="card p-6 text-center text-sm text-muted">
      {{ t('admin.settings.loadingText') }}
    </div>

    <!-- Error Empty State -->
    <div
      v-else-if="loadFailed && groups.length === 0"
      class="card flex flex-col items-center gap-3 p-6 text-center"
    >
      <p class="text-base font-semibold text-ink">{{ t('admin.settings.loadFailedTitle') }}</p>
      <p class="text-sm text-muted">{{ t('admin.settings.loadFailedDesc') }}</p>
      <button type="button" class="btn btn-secondary btn-sm" @click="loadSettings(false)">
        {{ t('admin.settings.retry') }}
      </button>
    </div>

    <!-- 7 Minimalist Setting Group Cards -->
    <div v-else class="flex flex-col gap-4">
      <form
        v-for="group in groups"
        :id="`admin-setting-group-${group.name}`"
        :key="group.name"
        class="card scroll-mt-20 p-4 sm:p-5"
        autocomplete="off"
        novalidate
        @submit.prevent="saveGroup(group)"
      >
        <!-- Group Header (Save stays consistently right-aligned on both short and long group titles) -->
        <div class="flex items-start justify-between gap-3 border-b border-line pb-3.5 sm:items-center">
          <div class="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1.5">
            <h2 class="text-lg font-bold text-ink">{{ groupTitle(group) }}</h2>
            <span class="rounded-md bg-surface-subtle px-2 py-0.5 font-mono text-sm text-muted">
              {{ group.name }}
            </span>
            <span
              v-if="hasMasterToggle(group)"
              class="badge"
              :class="isGroupEnabled(group) ? 'badge-success' : ''"
            >
              {{ isGroupEnabled(group) ? t('admin.settings.statusOn') : t('admin.settings.statusOff') }}
            </span>
            <span v-else class="badge" :class="group.configured ? 'badge-success' : ''">
              {{
                group.configured
                  ? t('admin.settings.statusConfigured')
                  : t('admin.settings.statusUnconfigured')
              }}
            </span>
          </div>

          <button type="submit" class="btn btn-primary btn-sm shrink-0" :disabled="savingGroup !== null">
            <Save class="size-4 shrink-0" aria-hidden="true" />
            <span>
              {{ savingGroup === group.name ? t('admin.settings.saving') : t('admin.settings.save') }}
            </span>
          </button>
        </div>

        <!-- Group Field Rows -->
        <div class="flex flex-col">
          <div
            v-for="field in group.fields"
            :key="field.id"
            class="grid grid-cols-1 items-start gap-3 border-t border-line py-3.5 transition-opacity first:border-t-0 last:pb-0.5 md:grid-cols-[minmax(0,1fr)_minmax(280px,420px)] md:items-center md:gap-4"
            :class="{ 'opacity-60': isFieldDimmed(group, field) }"
          >
            <!-- Field Label & Hint -->
            <div class="flex min-w-0 flex-col gap-1">
              <div class="flex flex-wrap items-center gap-2">
                <span v-if="field.immutable" class="text-sm font-semibold text-ink sm:text-base">
                  {{ fieldLabel(group.name, field) }}
                </span>
                <label v-else :for="inputId(field)" class="text-sm font-semibold text-ink sm:text-base">
                  {{ fieldLabel(group.name, field) }}
                </label>

                <span
                  v-if="field.secret"
                  class="badge gap-1 border-warning-border bg-warning-soft text-warning-ink"
                >
                  <Lock class="size-3.5 shrink-0" aria-hidden="true" />
                  <span>{{ t('admin.settings.secretBadge') }}</span>
                </span>
              </div>

              <p v-if="fieldHint(group.name, field)" class="text-sm leading-relaxed text-muted">
                {{ fieldHint(group.name, field) }}
              </p>
            </div>

            <!-- Field Control -->
            <div class="flex min-w-0 flex-col gap-1.5">
              <!-- Immutable Read-Only Secret (e.g. auth.pepper) -->
              <div
                v-if="field.immutable"
                class="flex min-h-10 flex-wrap items-center justify-between gap-2 rounded-control border border-dashed border-line-strong bg-surface-subtle px-3 py-1.5 text-sm text-ink-secondary"
              >
                <span class="badge" :class="field.is_set ? 'badge-success' : ''">
                  {{ field.is_set ? t('admin.settings.pepperAuto') : t('admin.settings.secretNotSet') }}
                </span>
                <span class="font-mono text-sm text-muted">
                  {{ t('admin.settings.immutableBadge') }}
                </span>
              </div>

              <!-- Boolean Switch -->
              <label
                v-else-if="field.type === 'bool'"
                class="inline-flex w-fit cursor-pointer items-center gap-2.5 select-none"
              >
                <input
                  :id="inputId(field)"
                  v-model="boolDrafts[field.id]"
                  type="checkbox"
                  class="rw-switch"
                  :disabled="savingGroup === group.name"
                />
                <span class="text-sm font-semibold text-ink-secondary">
                  {{ boolDrafts[field.id] ? t('admin.settings.stateOn') : t('admin.settings.stateOff') }}
                </span>
              </label>

              <!-- Editable Secret Password Input -->
              <template v-else-if="field.secret">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="badge" :class="field.is_set ? 'badge-success' : ''">
                    {{ field.is_set ? t('admin.settings.secretSet') : t('admin.settings.secretNotSet') }}
                  </span>
                  <span
                    v-if="field.is_set && field.masked_value"
                    class="font-mono text-sm break-all text-muted"
                  >
                    {{ field.masked_value }}
                  </span>
                </div>
                <input
                  :id="inputId(field)"
                  v-model="textDrafts[field.id]"
                  type="password"
                  autocomplete="new-password"
                  autocapitalize="none"
                  spellcheck="false"
                  class="input font-mono"
                  :placeholder="fieldPlaceholder(group.name, field)"
                  :disabled="savingGroup === group.name"
                />
              </template>

              <!-- Integer Input -->
              <input
                v-else-if="field.type === 'int'"
                :id="inputId(field)"
                :value="textDrafts[field.id] ?? ''"
                type="number"
                inputmode="numeric"
                autocomplete="off"
                :min="fieldIntRange(field)?.min"
                :max="fieldIntRange(field)?.max"
                class="input font-mono tabular-nums"
                :disabled="savingGroup === group.name"
                @input="onNumericInput(field.id, $event)"
              />

              <!-- Plain Text / URL Input -->
              <input
                v-else
                :id="inputId(field)"
                v-model="textDrafts[field.id]"
                :type="inputType(group.name, field)"
                autocomplete="off"
                autocapitalize="none"
                spellcheck="false"
                class="input font-mono"
                :placeholder="fieldPlaceholder(group.name, field)"
                :disabled="savingGroup === group.name"
              />
            </div>
          </div>
        </div>
      </form>
    </div>
  </section>
</template>
