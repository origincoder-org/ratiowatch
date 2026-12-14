<script setup lang="ts">
import { ChevronDown, ChevronUp, Plus } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  createChannel,
  deleteChannel,
  testChannel,
  updateChannel,
  type ChannelItem,
  type UpdateChannelReq,
} from '@/api/channels'
import { isApiError } from '@/api/client'
import ChannelSetupGuide from '@/components/monitor/ChannelSetupGuide.vue'
import BaseDialog from '@/components/ui/BaseDialog.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import {
  CHANNEL_KIND_LIST,
  ChannelKind,
  DeliveryStatus,
  channelKindLabel,
  channelKindTone,
  deliveryStatusLabel,
  deliveryStatusTone,
} from '@/config/monitor'
import { formatRelativeTime, formatTime } from '@/lib/format'
import { useToast } from '@/stores/toast'

const props = withDefaults(
  defineProps<{
    open: boolean
    channels: ChannelItem[]
    initialExpandForm?: boolean
  }>(),
  { initialExpandForm: false },
)

const emit = defineEmits<{
  close: []
  changed: []
}>()

const { t } = useI18n()
const toast = useToast()

const formOpen = ref(false)
const guideOpen = ref(true)
const editingChannel = ref<ChannelItem | null>(null)
const kind = ref<ChannelKind>(ChannelKind.Wecom)
const name = ref('')
const webhookUrl = ref('')
const secret = ref('')
const clearSecret = ref(false)
const botToken = ref('')
const chatId = ref('')

const formError = ref('')
const saving = ref(false)
const togglingId = ref<string | null>(null)
const testingId = ref<string | null>(null)
const deletingChannel = ref<ChannelItem | null>(null)
const deleting = ref(false)

const enabledCount = computed(() => props.channels.filter((c) => c.enabled).length)

function isWebhookBasedKind(k: ChannelKind): boolean {
  return (
    k === ChannelKind.Wecom ||
    k === ChannelKind.DingTalk ||
    k === ChannelKind.Feishu ||
    k === ChannelKind.Webhook
  )
}

function supportsSecretKind(k: ChannelKind): boolean {
  return k === ChannelKind.DingTalk || k === ChannelKind.Feishu || k === ChannelKind.Webhook
}

function webhookPlaceholderFor(k: ChannelKind): string {
  switch (k) {
    case ChannelKind.Wecom:
      return t('monitor.channelsDialog.wecomPlaceholder')
    case ChannelKind.DingTalk:
      return t('monitor.channelsDialog.dingtalkPlaceholder')
    case ChannelKind.Feishu:
      return t('monitor.channelsDialog.feishuPlaceholder')
    case ChannelKind.Webhook:
      return t('monitor.channelsDialog.webhookPlaceholder')
    default:
      return ''
  }
}

function secretPlaceholderFor(k: ChannelKind): string {
  switch (k) {
    case ChannelKind.DingTalk:
      return t('monitor.channelsDialog.secretPlaceholder')
    case ChannelKind.Feishu:
      return t('monitor.channelsDialog.feishuSecretPlaceholder')
    case ChannelKind.Webhook:
      return t('monitor.channelsDialog.webhookSecretPlaceholder')
    default:
      return t('monitor.channelsDialog.secretPlaceholder')
  }
}

function resetChannelForm(nextKind: ChannelKind = ChannelKind.Wecom) {
  editingChannel.value = null
  kind.value = nextKind
  name.value = ''
  webhookUrl.value = ''
  secret.value = ''
  clearSecret.value = false
  botToken.value = ''
  chatId.value = ''
  formError.value = ''
}

function openCreateForm() {
  resetChannelForm(ChannelKind.Wecom)
  guideOpen.value = true
  formOpen.value = true
}

function openEditForm(ch: ChannelItem) {
  editingChannel.value = ch
  kind.value = ch.kind
  name.value = ch.name
  webhookUrl.value = ''
  secret.value = ''
  clearSecret.value = false
  botToken.value = ''
  chatId.value = ''
  formError.value = ''
  guideOpen.value = false
  formOpen.value = true
}

function closeForm() {
  formOpen.value = false
  resetChannelForm()
}

function toggleAddForm() {
  if (formOpen.value) {
    closeForm()
  } else {
    openCreateForm()
  }
}

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) {
      deletingChannel.value = null
      return
    }
    if (props.initialExpandForm) {
      openCreateForm()
    } else {
      closeForm()
    }
  },
)

async function handleToggle(ch: ChannelItem) {
  if (togglingId.value) return
  togglingId.value = ch.id
  const nextEnabled = !ch.enabled
  try {
    await updateChannel(ch.id, { enabled: nextEnabled })
    const kindName = channelKindLabel(ch.kind)
    toast.success(
      nextEnabled
        ? t('monitor.channelsDialog.enabledToast', { kind: kindName, name: ch.name })
        : t('monitor.channelsDialog.disabledToast', { kind: kindName, name: ch.name }),
    )
    emit('changed')
  } catch (e) {
    toast.error(e)
  } finally {
    togglingId.value = null
  }
}

async function handleTest(ch: ChannelItem) {
  if (testingId.value) return
  testingId.value = ch.id
  try {
    await testChannel(ch.id)
    toast.success(t('monitor.channelsDialog.testedToast', { kind: channelKindLabel(ch.kind), name: ch.name }))
    emit('changed')
  } catch (e) {
    toast.error(e)
    emit('changed')
  } finally {
    testingId.value = null
  }
}

async function confirmDelete() {
  const ch = deletingChannel.value
  if (!ch || deleting.value) return
  deleting.value = true
  try {
    await deleteChannel(ch.id)
    toast.success(
      t('monitor.channelsDialog.deletedToast', { kind: channelKindLabel(ch.kind), name: ch.name }),
    )
    if (editingChannel.value?.id === ch.id) closeForm()
    deletingChannel.value = null
    emit('changed')
  } catch (e) {
    toast.error(e)
  } finally {
    deleting.value = false
  }
}

async function submitForm() {
  if (saving.value) return
  const cleanName = name.value.trim()
  if (!cleanName) {
    formError.value = t('monitor.channelsDialog.errorNameRequired')
    return
  }

  const cleanWebhook = webhookUrl.value.trim()
  const cleanSecret = secret.value.trim()
  const cleanToken = botToken.value.trim()
  const cleanChatId = chatId.value.trim()

  const editing = editingChannel.value
  if (!editing) {
    if (kind.value === ChannelKind.Wecom && !cleanWebhook) {
      formError.value = t('monitor.channelsDialog.errorWecomRequired')
      return
    }
    if (kind.value === ChannelKind.DingTalk && !cleanWebhook) {
      formError.value = t('monitor.channelsDialog.errorDingtalkRequired')
      return
    }
    if (kind.value === ChannelKind.Feishu && !cleanWebhook) {
      formError.value = t('monitor.channelsDialog.errorFeishuRequired')
      return
    }
    if (kind.value === ChannelKind.Webhook && !cleanWebhook) {
      formError.value = t('monitor.channelsDialog.errorWebhookRequired')
      return
    }
    if (kind.value === ChannelKind.Telegram && (!cleanToken || !cleanChatId)) {
      formError.value = t('monitor.channelsDialog.errorTelegramRequired')
      return
    }
  }

  formError.value = ''
  saving.value = true
  try {
    if (editing) {
      const req: UpdateChannelReq = { name: cleanName }
      if (isWebhookBasedKind(editing.kind)) {
        if (cleanWebhook) req.webhook_url = cleanWebhook
      }
      if (supportsSecretKind(editing.kind)) {
        if (clearSecret.value) {
          req.clear_secret = true
        } else if (cleanSecret) {
          req.secret = cleanSecret
        }
      }
      if (editing.kind === ChannelKind.Telegram) {
        if (cleanToken) req.bot_token = cleanToken
        if (cleanChatId) req.chat_id = cleanChatId
      }
      await updateChannel(editing.id, req)
      toast.success(
        t('monitor.channelsDialog.updatedToast', {
          kind: channelKindLabel(editing.kind),
          name: cleanName,
        }),
      )
    } else {
      await createChannel({
        kind: kind.value,
        name: cleanName,
        webhook_url: isWebhookBasedKind(kind.value) ? cleanWebhook : undefined,
        secret: supportsSecretKind(kind.value) && cleanSecret ? cleanSecret : undefined,
        bot_token: kind.value === ChannelKind.Telegram ? cleanToken : undefined,
        chat_id: kind.value === ChannelKind.Telegram ? cleanChatId : undefined,
        enabled: true,
      })
      toast.success(
        t('monitor.channelsDialog.createdToast', {
          kind: channelKindLabel(kind.value),
          name: cleanName,
        }),
      )
    }
    closeForm()
    emit('changed')
  } catch (e) {
    toast.error(e)
    formError.value = isApiError(e) ? e.message : String(e)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <BaseDialog
    :open="open"
    :title="t('monitor.channelsDialog.title')"
    :description="t('monitor.channelsDialog.desc')"
    width="lg"
    close-on-mask
    @close="emit('close')"
  >
    <div class="flex flex-col gap-4">
      <!-- List Header & Add Trigger -->
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h3 class="text-base font-bold text-ink">
          {{ t('monitor.channelsDialog.listHeading', { n: channels.length }) }}
        </h3>
        <button
          type="button"
          class="btn btn-soft-primary btn-sm"
          :aria-expanded="formOpen"
          @click="toggleAddForm"
        >
          <Plus v-if="!formOpen" class="size-4" aria-hidden="true" />
          <span>{{
            formOpen ? t('monitor.channelsDialog.collapseBtn') : t('monitor.channelsDialog.addBtn')
          }}</span>
        </button>
      </div>

      <!-- Existing Channels List -->
      <div
        v-if="channels.length === 0"
        class="rounded-row border border-dashed border-line-strong bg-surface-subtle px-4 py-6 text-center text-sm text-muted"
      >
        {{ t('monitor.channelsDialog.empty') }}
      </div>

      <div v-else class="flex flex-col gap-2">
        <div
          v-for="ch in channels"
          :key="ch.id"
          class="flex flex-col justify-between gap-3 rounded-row border border-line px-3.5 py-3 transition-colors sm:flex-row sm:items-center"
          :class="ch.enabled ? 'bg-surface' : 'bg-surface-subtle'"
        >
          <div class="flex min-w-0 flex-1 flex-col gap-1">
            <div class="flex flex-wrap items-center gap-2">
              <span
                class="inline-flex min-h-6 shrink-0 items-center rounded-badge border px-2 text-sm font-semibold"
                :class="channelKindTone(ch.kind)"
              >
                {{ channelKindLabel(ch.kind) }}
              </span>
              <span class="text-base font-semibold" :class="ch.enabled ? 'text-ink' : 'text-ink-secondary'">
                {{ ch.name }}
              </span>
              <span
                v-if="ch.has_secret"
                class="inline-flex min-h-6 items-center rounded-badge border border-neutral-border bg-neutral-soft px-2 text-sm font-medium text-neutral-ink"
              >
                {{ t('monitor.channelsDialog.signedBadge') }}
              </span>
              <span
                v-if="ch.last_delivery_status"
                class="inline-flex min-h-6 items-center gap-1 rounded-badge border px-2 text-sm font-semibold"
                :class="deliveryStatusTone(ch.last_delivery_status)"
                :title="
                  ch.last_delivery_at > 0
                    ? t('monitor.channelsDialog.lastDeliveryTooltip', {
                        status: deliveryStatusLabel(ch.last_delivery_status),
                        time: formatTime(ch.last_delivery_at),
                      })
                    : undefined
                "
              >
                <span>{{
                  t('monitor.channelsDialog.deliveryHealthBadge', {
                    status: deliveryStatusLabel(ch.last_delivery_status),
                  })
                }}</span>
              </span>
            </div>
            <span class="truncate font-mono text-sm text-muted">{{ ch.masked_target }}</span>
            <div
              v-if="ch.last_test_at > 0 || ch.last_delivery_at > 0"
              class="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-sm text-muted tabular-nums"
            >
              <span v-if="ch.last_test_at > 0" :title="formatTime(ch.last_test_at)">
                {{ t('monitor.channelsDialog.lastTestAt', { time: formatRelativeTime(ch.last_test_at) }) }}
              </span>
              <span v-if="ch.last_delivery_at > 0" :title="formatTime(ch.last_delivery_at)">
                {{
                  t('monitor.channelsDialog.lastDeliveryAt', {
                    time: formatRelativeTime(ch.last_delivery_at),
                  })
                }}
              </span>
            </div>
            <span v-if="ch.last_test_error" class="text-sm break-words text-danger-ink">
              {{ t('monitor.channelsDialog.lastTestError', { error: ch.last_test_error }) }}
            </span>
            <span
              v-if="ch.last_delivery_error"
              class="text-sm break-words"
              :class="
                ch.last_delivery_status === DeliveryStatus.Failed ? 'text-danger-ink' : 'text-warning-ink'
              "
            >
              {{ t('monitor.channelsDialog.lastDeliveryError', { error: ch.last_delivery_error }) }}
            </span>
          </div>

          <div
            class="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-line pt-2.5 sm:border-t-0 sm:pt-0"
          >
            <label
              class="inline-flex cursor-pointer items-center p-1"
              :title="
                ch.enabled
                  ? t('monitor.channelsDialog.toggleDisableTitle')
                  : t('monitor.channelsDialog.toggleEnableTitle')
              "
            >
              <input
                type="checkbox"
                role="switch"
                class="rw-switch"
                :checked="ch.enabled"
                :disabled="togglingId === ch.id"
                :aria-label="
                  t('monitor.channelsDialog.toggleAria', {
                    title: `${channelKindLabel(ch.kind)} · ${ch.name}`,
                  })
                "
                @change="handleToggle(ch)"
              />
            </label>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="testingId === ch.id"
              @click="handleTest(ch)"
            >
              {{
                testingId === ch.id
                  ? t('monitor.channelsDialog.testingBtn')
                  : t('monitor.channelsDialog.testBtn')
              }}
            </button>
            <button type="button" class="btn btn-secondary btn-sm" @click="openEditForm(ch)">
              {{ t('common.edit') }}
            </button>
            <button type="button" class="btn btn-danger-ghost btn-sm" @click="deletingChannel = ch">
              {{ t('common.delete') }}
            </button>
          </div>
        </div>
      </div>

      <!-- Expandable Add / Edit Channel Form Panel -->
      <form
        v-if="formOpen"
        class="flex flex-col gap-3 rounded-card border border-primary-border bg-primary-tint p-4"
        novalidate
        @submit.prevent="submitForm"
      >
        <div class="flex items-center justify-between gap-2">
          <h4 class="text-base font-bold text-primary-active">
            {{
              editingChannel
                ? t('monitor.channelsDialog.formEditTitle', { name: editingChannel.name })
                : t('monitor.channelsDialog.formAddTitle')
            }}
          </h4>
          <button type="button" class="btn-link" @click="closeForm">
            {{ t('monitor.channelsDialog.collapseShort') }}
          </button>
        </div>

        <!-- Channel Kind Selector -->
        <div class="flex flex-col gap-1.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-x-2 gap-y-0.5">
              <span id="rw-ch-kind-label" class="text-sm font-semibold text-ink-secondary">
                {{ t('monitor.channelsDialog.kindLabel') }}
              </span>
              <span v-if="editingChannel" class="text-sm text-muted">
                · {{ t('monitor.channelsDialog.kindLockedHint') }}
              </span>
            </div>
            <button
              type="button"
              class="btn-link"
              :aria-expanded="guideOpen"
              aria-controls="rw-channel-setup-guide"
              @click="guideOpen = !guideOpen"
            >
              <span>{{
                guideOpen
                  ? t('monitor.channelsDialog.guideCollapseBtn')
                  : t('monitor.channelsDialog.guideExpandBtn')
              }}</span>
              <ChevronUp v-if="guideOpen" class="size-4 shrink-0" aria-hidden="true" />
              <ChevronDown v-else class="size-4 shrink-0" aria-hidden="true" />
            </button>
          </div>
          <div
            class="grid grid-cols-2 gap-2 sm:grid-cols-3"
            role="radiogroup"
            aria-labelledby="rw-ch-kind-label"
          >
            <label
              v-for="k in CHANNEL_KIND_LIST"
              :key="k"
              class="flex min-h-9 items-center justify-center rounded-control border px-3 text-center text-sm font-semibold transition-colors"
              :class="[
                kind === k
                  ? 'border-primary bg-primary-soft text-primary-active'
                  : 'border-line-strong bg-surface text-ink-secondary hover:bg-surface-hover hover:text-ink',
                editingChannel ? 'cursor-not-allowed opacity-70' : 'cursor-pointer',
              ]"
            >
              <input
                type="radio"
                name="rw-channel-kind"
                :value="k"
                :checked="kind === k"
                :disabled="!!editingChannel"
                class="sr-only"
                @change="
                  () => {
                    kind = k
                    formError = ''
                  }
                "
              />
              <span>{{ channelKindLabel(k) }}</span>
            </label>
          </div>
        </div>

        <ChannelSetupGuide id="rw-channel-setup-guide" :kind="kind" :open="guideOpen" />

        <p v-if="editingChannel" class="text-sm text-muted">
          {{ t('monitor.channelsDialog.editCredentialHint') }}
        </p>

        <!-- Dynamic Fields -->
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="flex flex-col gap-1.5" :class="{ 'sm:col-span-2': kind === ChannelKind.Wecom }">
            <label class="text-sm font-semibold text-ink-secondary" for="rw-ch-name">
              {{ t('monitor.channelsDialog.nameLabel') }}
            </label>
            <input
              id="rw-ch-name"
              v-model="name"
              type="text"
              class="input"
              :placeholder="t('monitor.channelsDialog.namePlaceholder')"
              autocomplete="off"
            />
          </div>

          <!-- Optional Signing Secret paired next to Name (DingTalk / Feishu / Generic Webhook) -->
          <div v-if="supportsSecretKind(kind)" class="flex flex-col gap-1.5">
            <label class="text-sm font-semibold text-ink-secondary" for="rw-ch-secret">
              {{
                kind === ChannelKind.Webhook
                  ? t('monitor.channelsDialog.webhookSecretLabel')
                  : t('monitor.channelsDialog.secretLabel')
              }}
            </label>
            <input
              id="rw-ch-secret"
              v-model="secret"
              type="password"
              class="input font-mono"
              :disabled="clearSecret"
              :placeholder="
                editingChannel
                  ? t('monitor.channelsDialog.secretEditPlaceholder')
                  : secretPlaceholderFor(kind)
              "
              autocomplete="new-password"
              spellcheck="false"
            />
          </div>

          <!-- Telegram Chat ID paired next to Name -->
          <div v-if="kind === ChannelKind.Telegram" class="flex flex-col gap-1.5">
            <label class="text-sm font-semibold text-ink-secondary" for="rw-ch-chatid">
              {{ t('monitor.channelsDialog.chatIdLabel') }}
            </label>
            <input
              id="rw-ch-chatid"
              v-model="chatId"
              type="text"
              class="input font-mono"
              :placeholder="
                editingChannel
                  ? t('monitor.channelsDialog.editCredentialPlaceholder')
                  : t('monitor.channelsDialog.chatIdPlaceholder')
              "
              autocomplete="off"
              spellcheck="false"
            />
          </div>

          <!-- Webhook URL (WeCom / DingTalk / Feishu / Generic Webhook) -->
          <div v-if="isWebhookBasedKind(kind)" class="flex flex-col gap-1.5 sm:col-span-2">
            <label class="text-sm font-semibold text-ink-secondary" for="rw-ch-webhook">
              {{ t('monitor.channelsDialog.webhookLabel') }}
            </label>
            <input
              id="rw-ch-webhook"
              v-model="webhookUrl"
              type="url"
              class="input font-mono"
              :placeholder="
                editingChannel
                  ? t('monitor.channelsDialog.editCredentialPlaceholder')
                  : webhookPlaceholderFor(kind)
              "
              autocomplete="off"
              spellcheck="false"
            />
          </div>

          <!-- Clear Secret Option on Edit (DingTalk / Feishu / Webhook) -->
          <label
            v-if="editingChannel && supportsSecretKind(kind) && editingChannel.has_secret"
            class="flex cursor-pointer items-center gap-2.5 text-sm text-ink-secondary sm:col-span-2"
          >
            <input v-model="clearSecret" type="checkbox" class="rw-check" />
            <span>{{ t('monitor.channelsDialog.clearSecretLabel') }}</span>
          </label>

          <!-- Telegram Bot Token -->
          <div v-if="kind === ChannelKind.Telegram" class="flex flex-col gap-1.5 sm:col-span-2">
            <label class="text-sm font-semibold text-ink-secondary" for="rw-ch-token">
              {{ t('monitor.channelsDialog.botTokenLabel') }}
            </label>
            <input
              id="rw-ch-token"
              v-model="botToken"
              type="password"
              class="input font-mono"
              :placeholder="
                editingChannel
                  ? t('monitor.channelsDialog.editCredentialPlaceholder')
                  : t('monitor.channelsDialog.botTokenPlaceholder')
              "
              autocomplete="new-password"
              spellcheck="false"
            />
          </div>
        </div>

        <div
          v-if="formError"
          class="rounded-control border border-danger-border bg-danger-soft px-3 py-2 text-sm font-medium text-danger-ink"
          role="alert"
        >
          {{ formError }}
        </div>

        <div class="flex justify-end gap-2 pt-1">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="saving" @click="closeForm">
            {{ t('common.cancel') }}
          </button>
          <button type="submit" class="btn btn-primary btn-sm" :disabled="saving">
            {{ saving ? t('monitor.channelsDialog.savingBtn') : t('monitor.channelsDialog.saveBtn') }}
          </button>
        </div>
      </form>
    </div>

    <template #footer-left>
      <span class="text-sm text-muted">
        {{
          t(
            'monitor.channelsDialog.footerSummary',
            { enabled: enabledCount, total: channels.length },
            channels.length,
          )
        }}
      </span>
    </template>

    <template #footer>
      <button type="button" class="btn btn-primary" @click="emit('close')">
        {{ t('common.done') }}
      </button>
    </template>
  </BaseDialog>

  <ConfirmDialog
    :open="!!deletingChannel"
    :title="t('monitor.channelsDialog.deleteTitle')"
    :description="
      t('monitor.channelsDialog.deleteDesc', {
        name: deletingChannel ? `${channelKindLabel(deletingChannel.kind)} · ${deletingChannel.name}` : '',
      })
    "
    :confirm-text="t('monitor.channelsDialog.deleteConfirm')"
    danger
    :busy="deleting"
    @close="deletingChannel = null"
    @confirm="confirmDelete"
  />
</template>
