<script setup lang="ts">
import { Eye, EyeOff, KeyRound, Laptop, RefreshCw, ShieldAlert, User } from 'lucide-vue-next'
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { changePassword, listSessions, revokeSession, type SessionItem } from '@/api/auth'
import { isApiError } from '@/api/client'
import BaseDialog from '@/components/ui/BaseDialog.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import { SiteLanguage } from '@/config/locale'
import { formatRelativeTime, formatTime, summarizeUserAgent, utf8ByteLength } from '@/lib/format'
import { useAuth } from '@/stores/auth'
import { useToast } from '@/stores/toast'

type AccountTab = 'profile' | 'password' | 'sessions'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  close: []
}>()

const { t } = useI18n()
const auth = useAuth()
const toast = useToast()
const uid = useId()

const TABS: readonly AccountTab[] = ['profile', 'password', 'sessions']
const activeTab = ref<AccountTab>('profile')
const tabRefs = ref<(HTMLButtonElement | null)[]>([])

// Profile & notification language state (资料与通知偏好状态)
const nickname = ref('')
const notifyLang = ref<SiteLanguage>(SiteLanguage.Chinese)
const savingProfile = ref(false)
const profileError = ref('')

// Change password state (修改密码状态)
const currentPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const showCurrentPw = ref(false)
const showNewPw = ref(false)
const showConfirmPw = ref(false)
const pwTouched = ref({ current: false, next: false, confirm: false })
const pwSubmitted = ref(false)
const savingPassword = ref(false)
const pwFormError = ref('')
const pwSuccessBanner = ref('')

// Active sessions state (活跃会话状态)
const sessions = ref<SessionItem[]>([])
const loadingSessions = ref(false)
const sessionsLoaded = ref(false)
const sessionsError = ref('')
const revokingTarget = ref<SessionItem | null>(null)
const revokingBusy = ref(false)

let sessionReqSeq = 0

const nicknameCharCount = computed(() => Array.from(nickname.value.trim()).length)

const currentPwError = computed(() => {
  if (!pwTouched.value.current && !pwSubmitted.value) return ''
  if (!currentPassword.value) return t('monitor.accountDialog.errCurrentPwRequired')
  return ''
})

const newPwError = computed(() => {
  if (!pwTouched.value.next && !pwSubmitted.value) return ''
  const bytes = utf8ByteLength(newPassword.value)
  if (bytes < 8 || bytes > 72) return t('monitor.accountDialog.errNewPwBytes')
  if (currentPassword.value && newPassword.value === currentPassword.value) {
    return t('monitor.accountDialog.errNewPwSame')
  }
  return ''
})

const confirmPwError = computed(() => {
  if (!pwTouched.value.confirm && !pwSubmitted.value) return ''
  if (!confirmPassword.value || confirmPassword.value !== newPassword.value) {
    return t('monitor.accountDialog.errConfirmMismatch')
  }
  return ''
})

function tabId(tab: AccountTab): string {
  return `${uid}-tab-${tab}`
}

function hydrateProfile() {
  nickname.value = auth.user?.nickname ?? ''
  notifyLang.value =
    auth.user?.notify_lang === SiteLanguage.English ? SiteLanguage.English : SiteLanguage.Chinese
  profileError.value = ''
}

function resetPasswordForm() {
  currentPassword.value = ''
  newPassword.value = ''
  confirmPassword.value = ''
  showCurrentPw.value = false
  showNewPw.value = false
  showConfirmPw.value = false
  pwTouched.value = { current: false, next: false, confirm: false }
  pwSubmitted.value = false
  pwFormError.value = ''
  pwSuccessBanner.value = ''
}

async function fetchSessions() {
  const seq = ++sessionReqSeq
  loadingSessions.value = true
  sessionsError.value = ''
  try {
    const resp = await listSessions()
    if (seq !== sessionReqSeq) return
    sessions.value = resp.items ?? []
    sessionsLoaded.value = true
  } catch (e) {
    if (seq !== sessionReqSeq) return
    sessionsError.value = isApiError(e) ? e.message : String(e)
  } finally {
    if (seq === sessionReqSeq) loadingSessions.value = false
  }
}

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) {
      sessionReqSeq++
      revokingTarget.value = null
      return
    }
    activeTab.value = 'profile'
    hydrateProfile()
    resetPasswordForm()
    sessionsLoaded.value = false
    sessionsError.value = ''
  },
)

function selectTab(tab: AccountTab) {
  activeTab.value = tab
  if (tab === 'sessions' && !sessionsLoaded.value) {
    void fetchSessions()
  }
}

function onTabKeydown(e: KeyboardEvent, idx: number) {
  let nextIdx: number
  if (e.key === 'ArrowRight') nextIdx = (idx + 1) % TABS.length
  else if (e.key === 'ArrowLeft') nextIdx = (idx - 1 + TABS.length) % TABS.length
  else if (e.key === 'Home') nextIdx = 0
  else if (e.key === 'End') nextIdx = TABS.length - 1
  else return
  e.preventDefault()
  const nextTab = TABS[nextIdx]!
  selectTab(nextTab)
  tabRefs.value[nextIdx]?.focus()
}

async function submitProfile() {
  if (savingProfile.value) return
  const cleanNick = nickname.value.trim()
  if (Array.from(cleanNick).length > 64) {
    profileError.value = t('monitor.accountDialog.errNicknameTooLong')
    return
  }
  profileError.value = ''
  savingProfile.value = true
  try {
    await auth.updateProfile({
      nickname: cleanNick,
      notify_lang: notifyLang.value,
    })
    nickname.value = cleanNick
    toast.success(t('monitor.accountDialog.profileSavedToast'))
  } catch (e) {
    const msg = isApiError(e) ? e.message : String(e)
    profileError.value = msg
    toast.error(e)
  } finally {
    savingProfile.value = false
  }
}

async function submitPassword() {
  if (savingPassword.value) return
  pwSubmitted.value = true
  pwFormError.value = ''
  pwSuccessBanner.value = ''
  if (currentPwError.value || newPwError.value || confirmPwError.value) return

  savingPassword.value = true
  try {
    const resp = await changePassword({
      current_password: currentPassword.value,
      new_password: newPassword.value,
    })
    const revoked = resp.revoked_session_count ?? 0
    const successMsg =
      revoked > 0
        ? t('monitor.accountDialog.passwordChangedWithRevoked', { count: revoked }, revoked)
        : t('monitor.accountDialog.passwordChangedOnlyCurrent')
    resetPasswordForm()
    pwSuccessBanner.value = successMsg
    sessionsLoaded.value = false
    toast.success(successMsg)
  } catch (e) {
    const msg = isApiError(e) ? e.message : String(e)
    pwFormError.value = msg
    toast.error(e)
  } finally {
    savingPassword.value = false
  }
}

async function confirmRevokeSession() {
  const target = revokingTarget.value
  if (!target || revokingBusy.value) return
  revokingBusy.value = true
  try {
    await revokeSession(target.id)
    toast.success(t('monitor.accountDialog.sessionRevokedToast'))
    revokingTarget.value = null
    await fetchSessions()
  } catch (e) {
    toast.error(e)
  } finally {
    revokingBusy.value = false
  }
}
</script>

<template>
  <BaseDialog
    :open="open"
    :title="t('monitor.accountDialog.title')"
    :description="t('monitor.accountDialog.desc')"
    width="md"
    close-on-mask
    @close="emit('close')"
  >
    <div class="flex flex-col gap-4">
      <!-- Accessible Single-Row Tablist (Modern Web Guidance: aria-selected drives underline shape + color) -->
      <div
        role="tablist"
        :aria-label="t('monitor.accountDialog.tabsAria')"
        class="flex flex-nowrap overflow-x-auto border-b border-line"
      >
        <button
          v-for="(tab, idx) in TABS"
          :id="tabId(tab)"
          :key="tab"
          :ref="(el) => (tabRefs[idx] = el as HTMLButtonElement | null)"
          type="button"
          role="tab"
          :aria-selected="activeTab === tab"
          :tabindex="activeTab === tab ? 0 : -1"
          class="relative inline-flex min-h-10 flex-none cursor-pointer items-center gap-2 px-4 text-sm font-semibold whitespace-nowrap transition-colors focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none focus-visible:ring-inset"
          :class="
            activeTab === tab
              ? 'text-primary-active after:absolute after:inset-x-2 after:bottom-0 after:border-b-2 after:border-primary after:content-[\'\']'
              : 'text-muted hover:text-ink'
          "
          @click="selectTab(tab)"
          @keydown="onTabKeydown($event, idx)"
        >
          <User v-if="tab === 'profile'" class="size-4 shrink-0" aria-hidden="true" />
          <KeyRound v-else-if="tab === 'password'" class="size-4 shrink-0" aria-hidden="true" />
          <Laptop v-else class="size-4 shrink-0" aria-hidden="true" />
          <span>{{ t(`monitor.accountDialog.tab.${tab}`) }}</span>
        </button>
      </div>

      <!-- Tab 1: Profile & Notification Language -->
      <div role="tabpanel" :aria-labelledby="tabId('profile')" :hidden="activeTab !== 'profile'">
        <form class="flex flex-col gap-4" novalidate @submit.prevent="submitProfile">
          <div class="flex flex-col gap-1.5">
            <span class="text-sm font-semibold text-ink-secondary">
              {{ t('monitor.accountDialog.emailLabel') }}
            </span>
            <div
              class="flex min-h-10 items-center justify-between gap-2 rounded-control border border-line bg-surface-subtle px-3 font-mono text-sm text-ink-secondary"
            >
              <span class="truncate">{{ auth.user?.email || '-' }}</span>
              <span class="shrink-0 font-sans text-sm text-muted">
                {{ t('monitor.accountDialog.emailReadonly') }}
              </span>
            </div>
          </div>

          <div class="flex flex-col gap-1.5">
            <div class="flex items-center justify-between gap-2">
              <label class="text-sm font-semibold text-ink-secondary" :for="`${uid}-nickname`">
                {{ t('monitor.accountDialog.nicknameLabel') }}
              </label>
              <span class="font-mono text-sm text-muted tabular-nums">{{ nicknameCharCount }}/64</span>
            </div>
            <input
              :id="`${uid}-nickname`"
              v-model="nickname"
              type="text"
              maxlength="64"
              class="input"
              :placeholder="t('monitor.accountDialog.nicknamePlaceholder')"
              autocomplete="nickname"
            />
          </div>

          <div class="flex flex-col gap-1.5">
            <span :id="`${uid}-notify-lang-label`" class="text-sm font-semibold text-ink-secondary">
              {{ t('monitor.accountDialog.notifyLangLabel') }}
            </span>
            <p class="text-sm text-muted">{{ t('monitor.accountDialog.notifyLangHint') }}</p>
            <div
              class="grid grid-cols-2 gap-2"
              role="radiogroup"
              :aria-labelledby="`${uid}-notify-lang-label`"
            >
              <label
                class="flex min-h-10 cursor-pointer items-center justify-center gap-2 rounded-control border px-3 py-2 text-sm font-semibold transition-colors"
                :class="
                  notifyLang === SiteLanguage.Chinese
                    ? 'border-primary bg-primary-soft text-primary-active'
                    : 'border-line-strong bg-surface text-ink-secondary hover:bg-surface-hover hover:text-ink'
                "
              >
                <input
                  type="radio"
                  :name="`${uid}-notify-lang`"
                  :value="SiteLanguage.Chinese"
                  :checked="notifyLang === SiteLanguage.Chinese"
                  class="sr-only"
                  @change="notifyLang = SiteLanguage.Chinese"
                />
                <span>{{ t('monitor.accountDialog.notifyLangZh') }}</span>
              </label>
              <label
                class="flex min-h-10 cursor-pointer items-center justify-center gap-2 rounded-control border px-3 py-2 text-sm font-semibold transition-colors"
                :class="
                  notifyLang === SiteLanguage.English
                    ? 'border-primary bg-primary-soft text-primary-active'
                    : 'border-line-strong bg-surface text-ink-secondary hover:bg-surface-hover hover:text-ink'
                "
              >
                <input
                  type="radio"
                  :name="`${uid}-notify-lang`"
                  :value="SiteLanguage.English"
                  :checked="notifyLang === SiteLanguage.English"
                  class="sr-only"
                  @change="notifyLang = SiteLanguage.English"
                />
                <span>{{ t('monitor.accountDialog.notifyLangEn') }}</span>
              </label>
            </div>
          </div>

          <div
            v-if="profileError"
            role="alert"
            class="rounded-control border border-danger-border bg-danger-soft px-3 py-2 text-sm font-medium text-danger-ink"
          >
            {{ profileError }}
          </div>

          <div class="flex justify-end pt-1">
            <button type="submit" class="btn btn-primary" :disabled="savingProfile">
              {{
                savingProfile
                  ? t('monitor.accountDialog.savingProfile')
                  : t('monitor.accountDialog.saveProfileBtn')
              }}
            </button>
          </div>
        </form>
      </div>

      <!-- Tab 2: Change Password -->
      <div role="tabpanel" :aria-labelledby="tabId('password')" :hidden="activeTab !== 'password'">
        <form class="flex flex-col gap-4" novalidate @submit.prevent="submitPassword">
          <div
            v-if="pwSuccessBanner"
            role="status"
            class="rounded-control border border-success-border bg-success-soft px-3.5 py-2.5 text-sm font-medium text-success-ink"
          >
            {{ pwSuccessBanner }}
          </div>

          <div class="flex flex-col gap-1.5">
            <label class="text-sm font-semibold text-ink-secondary" :for="`${uid}-cur-pw`">
              {{ t('monitor.accountDialog.currentPwLabel') }}
            </label>
            <div class="relative">
              <input
                :id="`${uid}-cur-pw`"
                v-model="currentPassword"
                :type="showCurrentPw ? 'text' : 'password'"
                class="input pr-11"
                :class="{ 'border-danger': !!currentPwError }"
                :aria-invalid="currentPwError ? 'true' : 'false'"
                :aria-describedby="currentPwError ? `${uid}-cur-pw-err` : undefined"
                autocomplete="current-password"
                :placeholder="t('monitor.accountDialog.currentPwPlaceholder')"
                @blur="pwTouched.current = true"
              />
              <button
                type="button"
                class="icon-btn absolute top-1/2 right-1 -translate-y-1/2"
                :aria-label="showCurrentPw ? t('login.hidePassword') : t('login.showPassword')"
                @click="showCurrentPw = !showCurrentPw"
              >
                <EyeOff v-if="showCurrentPw" class="size-4" aria-hidden="true" />
                <Eye v-else class="size-4" aria-hidden="true" />
              </button>
            </div>
            <p v-if="currentPwError" :id="`${uid}-cur-pw-err`" class="text-sm text-danger-ink">
              {{ currentPwError }}
            </p>
          </div>

          <div class="flex flex-col gap-1.5">
            <label class="text-sm font-semibold text-ink-secondary" :for="`${uid}-new-pw`">
              {{ t('monitor.accountDialog.newPwLabel') }}
            </label>
            <p :id="`${uid}-new-pw-hint`" class="text-sm text-muted">
              {{ t('monitor.accountDialog.newPwHint') }}
            </p>
            <div class="relative">
              <input
                :id="`${uid}-new-pw`"
                v-model="newPassword"
                :type="showNewPw ? 'text' : 'password'"
                class="input pr-11"
                :class="{ 'border-danger': !!newPwError }"
                :aria-invalid="newPwError ? 'true' : 'false'"
                :aria-describedby="newPwError ? `${uid}-new-pw-hint ${uid}-new-pw-err` : `${uid}-new-pw-hint`"
                autocomplete="new-password"
                :placeholder="t('monitor.accountDialog.newPwPlaceholder')"
                @blur="pwTouched.next = true"
              />
              <button
                type="button"
                class="icon-btn absolute top-1/2 right-1 -translate-y-1/2"
                :aria-label="showNewPw ? t('login.hidePassword') : t('login.showPassword')"
                @click="showNewPw = !showNewPw"
              >
                <EyeOff v-if="showNewPw" class="size-4" aria-hidden="true" />
                <Eye v-else class="size-4" aria-hidden="true" />
              </button>
            </div>
            <p v-if="newPwError" :id="`${uid}-new-pw-err`" class="text-sm text-danger-ink">
              {{ newPwError }}
            </p>
          </div>

          <div class="flex flex-col gap-1.5">
            <label class="text-sm font-semibold text-ink-secondary" :for="`${uid}-confirm-pw`">
              {{ t('monitor.accountDialog.confirmPwLabel') }}
            </label>
            <div class="relative">
              <input
                :id="`${uid}-confirm-pw`"
                v-model="confirmPassword"
                :type="showConfirmPw ? 'text' : 'password'"
                class="input pr-11"
                :class="{ 'border-danger': !!confirmPwError }"
                :aria-invalid="confirmPwError ? 'true' : 'false'"
                :aria-describedby="confirmPwError ? `${uid}-confirm-pw-err` : undefined"
                autocomplete="new-password"
                :placeholder="t('monitor.accountDialog.confirmPwPlaceholder')"
                @blur="pwTouched.confirm = true"
              />
              <button
                type="button"
                class="icon-btn absolute top-1/2 right-1 -translate-y-1/2"
                :aria-label="showConfirmPw ? t('login.hidePassword') : t('login.showPassword')"
                @click="showConfirmPw = !showConfirmPw"
              >
                <EyeOff v-if="showConfirmPw" class="size-4" aria-hidden="true" />
                <Eye v-else class="size-4" aria-hidden="true" />
              </button>
            </div>
            <p v-if="confirmPwError" :id="`${uid}-confirm-pw-err`" class="text-sm text-danger-ink">
              {{ confirmPwError }}
            </p>
          </div>

          <div
            class="flex items-start gap-2 rounded-row border border-warning-border bg-warning-soft px-3 py-2.5 text-sm text-warning-ink"
          >
            <ShieldAlert class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
            <span>{{ t('monitor.accountDialog.pwRevokeNotice') }}</span>
          </div>

          <div
            v-if="pwFormError"
            role="alert"
            class="rounded-control border border-danger-border bg-danger-soft px-3 py-2 text-sm font-medium text-danger-ink"
          >
            {{ pwFormError }}
          </div>

          <div class="flex justify-end pt-1">
            <button type="submit" class="btn btn-primary" :disabled="savingPassword">
              {{
                savingPassword
                  ? t('monitor.accountDialog.changingPw')
                  : t('monitor.accountDialog.changePwBtn')
              }}
            </button>
          </div>
        </form>
      </div>

      <!-- Tab 3: Active Sessions -->
      <div role="tabpanel" :aria-labelledby="tabId('sessions')" :hidden="activeTab !== 'sessions'">
        <div class="flex flex-col gap-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <p class="text-sm text-muted">
              {{ t('monitor.accountDialog.sessionsSummary', { count: sessions.length }, sessions.length) }}
            </p>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="loadingSessions"
              @click="fetchSessions"
            >
              <RefreshCw class="size-4" :class="{ 'animate-spin': loadingSessions }" aria-hidden="true" />
              <span>{{ t('monitor.accountDialog.refreshSessions') }}</span>
            </button>
          </div>

          <div
            v-if="sessionsError"
            role="alert"
            class="rounded-row border border-danger-border bg-danger-soft px-3.5 py-2.5 text-sm text-danger-ink"
          >
            {{ sessionsError }}
          </div>

          <div
            v-else-if="loadingSessions && sessions.length === 0"
            class="rounded-row border border-line bg-surface-subtle px-4 py-8 text-center text-sm text-muted"
          >
            {{ t('common.loading') }}
          </div>

          <div
            v-else-if="sessions.length === 0"
            class="rounded-row border border-dashed border-line-strong bg-surface-subtle px-4 py-8 text-center text-sm text-muted"
          >
            {{ t('monitor.accountDialog.sessionsEmpty') }}
          </div>

          <ul v-else class="flex flex-col gap-2.5" role="list">
            <li
              v-for="s in sessions"
              :key="s.id"
              class="flex flex-col justify-between gap-2.5 rounded-row border p-3.5 sm:flex-row sm:items-center"
              :class="s.is_current ? 'border-primary-border bg-primary-tint' : 'border-line bg-surface'"
            >
              <div class="flex min-w-0 flex-1 flex-col gap-1">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="text-base font-semibold text-ink" :title="s.user_agent || undefined">
                    {{ summarizeUserAgent(s.user_agent) }}
                  </span>
                  <span v-if="s.is_current" class="badge badge-success">
                    {{ t('monitor.accountDialog.currentDeviceBadge') }}
                  </span>
                </div>
                <div class="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-sm text-ink-secondary">
                  <span class="font-mono">{{ s.ip || '-' }}</span>
                  <span class="tabular-nums" :title="formatTime(s.last_seen_at || s.created_at)">
                    {{
                      t('monitor.accountDialog.sessionLastSeen', {
                        time: formatRelativeTime(s.last_seen_at || s.created_at),
                      })
                    }}
                  </span>
                </div>
                <div
                  class="flex flex-wrap items-center gap-x-3 gap-y-0.5 font-mono text-sm text-muted tabular-nums"
                >
                  <span>{{
                    t('monitor.accountDialog.sessionCreated', { time: formatTime(s.created_at) })
                  }}</span>
                  <span>{{
                    t('monitor.accountDialog.sessionExpires', { time: formatTime(s.expires_at) })
                  }}</span>
                </div>
              </div>

              <div v-if="!s.is_current" class="flex shrink-0 justify-end">
                <button type="button" class="btn btn-danger-ghost btn-sm" @click="revokingTarget = s">
                  {{ t('monitor.accountDialog.revokeSessionBtn') }}
                </button>
              </div>
            </li>
          </ul>
        </div>
      </div>
    </div>

    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">
        {{ t('common.close') }}
      </button>
    </template>
  </BaseDialog>

  <ConfirmDialog
    :open="!!revokingTarget"
    :title="t('monitor.accountDialog.revokeTitle')"
    :description="
      t('monitor.accountDialog.revokeDesc', {
        device: summarizeUserAgent(revokingTarget?.user_agent ?? ''),
        ip: revokingTarget?.ip || '-',
      })
    "
    :confirm-text="t('monitor.accountDialog.revokeConfirm')"
    danger
    :busy="revokingBusy"
    @close="revokingTarget = null"
    @confirm="confirmRevokeSession"
  />
</template>
