<script setup lang="ts">
import { ChevronDown, RefreshCw, Search, X } from 'lucide-vue-next'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ChannelItem } from '@/api/channels'
import { isApiError } from '@/api/client'
import { createFollow, type FollowGroupInput, type FollowedSiteItem } from '@/api/follows'
import { previewSite, type PreviewGroupItem } from '@/api/sites'
import BaseDialog from '@/components/ui/BaseDialog.vue'
import {
  PREVIEW_PROTOCOL_LIST,
  PROXY_MODE_LIST,
  PreviewProtocol,
  Protocol,
  ProxyMode,
  channelKindLabel,
  channelKindTone,
  previewProtocolHint,
  previewProtocolLabel,
  protocolDefaultPath,
  protocolLabel,
  proxyModeLabel,
} from '@/config/monitor'
import {
  extractHostDetails,
  formatRatioMicros,
  parsePercentInputToBps,
  parseRatioInputToMicros,
} from '@/lib/ratio'
import type { SitePrefill } from '@/lib/redirect'
import { useToast } from '@/stores/toast'

const props = withDefaults(
  defineProps<{
    open: boolean
    channels: ChannelItem[]
    proxyConfigured?: boolean
    prefill?: SitePrefill | null
    preserveState?: boolean
  }>(),
  { proxyConfigured: false, prefill: null, preserveState: false },
)

const emit = defineEmits<{
  close: []
  created: [site: FollowedSiteItem]
  openChannels: []
}>()

const { t } = useI18n()
const toast = useToast()

const host = ref('')
const protocolChoice = ref<PreviewProtocol>(PreviewProtocol.Auto)
const resolvedProtocol = ref<Protocol>(Protocol.Sub2API)
const resolvedPath = ref('')
const ratioPath = ref('')
const proxyMode = ref<ProxyMode>(ProxyMode.Auto)
const fetchedGroups = ref<PreviewGroupItem[]>([])
const selectedGroupKeys = ref<string[]>([])
const groupSearchQuery = ref('')
const batchThreshold = ref('')
const batchThresholdError = ref('')
const groupThresholds = ref<Record<string, string>>({})
const thresholdErrors = ref<Record<string, boolean>>({})
const selectedChannelIds = ref<string[]>([])
const knownChannelIds = ref<Set<string>>(new Set())

// Site remark & noise-reduction policy (站点备注与告警降噪策略)
const remark = ref('')
const muted = ref(false)
const notifyOnlyIncrease = ref(false)
const minDeltaPercent = ref('')
const minDeltaError = ref(false)
const aggregateAlerts = ref(true)
const showNoiseConfig = ref(false)

const previewLoading = ref(false)
const previewError = ref('')
const previewSummary = ref('')
const previewTargetKey = ref('')
const formError = ref('')
const submitting = ref(false)

let fetchSeq = 0
let debounceTimer: ReturnType<typeof setTimeout> | undefined

const hostDetails = computed(() => extractHostDetails(host.value))
const remarkCharCount = computed(() => Array.from(remark.value.trim()).length)

const filteredGroups = computed(() => {
  const needle = groupSearchQuery.value.trim().toLowerCase()
  if (!needle) return fetchedGroups.value
  return fetchedGroups.value.filter((g) => g.name.toLowerCase().includes(needle))
})

const hasCustomNoisePolicy = computed(
  () =>
    muted.value || notifyOnlyIncrease.value || minDeltaPercent.value.trim() !== '' || !aggregateAlerts.value,
)

const defaultPath = computed(() =>
  protocolChoice.value === PreviewProtocol.Auto ? '' : protocolDefaultPath(protocolChoice.value),
)

const isCustomPath = computed(() => {
  const val = ratioPath.value.trim()
  if (protocolChoice.value === PreviewProtocol.Auto) return val !== ''
  return val !== '' && val !== defaultPath.value
})

function buildPreviewTargetKey(
  rawHost: string,
  proto: PreviewProtocol,
  rawPath: string,
  mode: ProxyMode,
): string {
  const cleanHost = extractHostDetails(rawHost).host
  const trimmedPath = rawPath.trim()
  const effectivePath = trimmedPath || (proto === PreviewProtocol.Auto ? '' : protocolDefaultPath(proto))
  const modePart = props.proxyConfigured ? mode : ProxyMode.Auto
  return `${cleanHost}|${proto}|${effectivePath}|${modePart}`
}

const currentTargetKey = computed(() =>
  buildPreviewTargetKey(host.value, protocolChoice.value, ratioPath.value, proxyMode.value),
)

// Require the previewed group list to match the exact current host/protocol/path/proxyMode before submit
// (确保提交的分组归属当前输入的域名、协议、路径与访问方式)
const canSubmit = computed(
  () =>
    !submitting.value &&
    !previewLoading.value &&
    previewTargetKey.value !== '' &&
    previewTargetKey.value === currentTargetKey.value,
)

function clearDebounce() {
  if (debounceTimer !== undefined) {
    clearTimeout(debounceTimer)
    debounceTimer = undefined
  }
}

function resetForm() {
  clearDebounce()
  fetchSeq++
  host.value = ''
  protocolChoice.value = PreviewProtocol.Auto
  resolvedProtocol.value = Protocol.Sub2API
  resolvedPath.value = ''
  ratioPath.value = ''
  proxyMode.value = ProxyMode.Auto
  fetchedGroups.value = []
  selectedGroupKeys.value = []
  groupSearchQuery.value = ''
  batchThreshold.value = ''
  batchThresholdError.value = ''
  groupThresholds.value = {}
  thresholdErrors.value = {}
  remark.value = ''
  muted.value = false
  notifyOnlyIncrease.value = false
  minDeltaPercent.value = ''
  minDeltaError.value = false
  aggregateAlerts.value = true
  showNoiseConfig.value = false
  selectedChannelIds.value = props.channels.filter((c) => c.enabled).map((c) => c.id)
  knownChannelIds.value = new Set(props.channels.map((c) => c.id))
  previewLoading.value = false
  previewError.value = ''
  previewSummary.value = ''
  previewTargetKey.value = ''
  formError.value = ''
}

function applyPrefill(prefill: SitePrefill) {
  host.value = prefill.host
  protocolChoice.value = prefill.protocol ?? PreviewProtocol.Auto
  ratioPath.value =
    prefill.ratioPath ??
    (protocolChoice.value === PreviewProtocol.Auto ? '' : protocolDefaultPath(protocolChoice.value))
  schedulePreview(true)
}

function syncChannelsOnReturn() {
  const existingIds = new Set(props.channels.map((c) => c.id))
  const kept = selectedChannelIds.value.filter((id) => existingIds.has(id))
  // Auto-select newly added enabled channels when returning from the channel manager (从渠道弹窗返回时自动勾选新建且已启用的渠道)
  for (const ch of props.channels) {
    if (!knownChannelIds.value.has(ch.id) && ch.enabled && !kept.includes(ch.id)) {
      kept.push(ch.id)
    }
  }
  selectedChannelIds.value = kept
  knownChannelIds.value = existingIds
}

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) {
      clearDebounce()
      return
    }
    if (props.preserveState) {
      syncChannelsOnReturn()
    } else {
      resetForm()
      if (props.prefill?.host) {
        applyPrefill(props.prefill)
      }
    }
  },
)

watch(
  () => props.channels,
  () => {
    if (props.open) syncChannelsOnReturn()
  },
  { deep: false },
)

onBeforeUnmount(clearDebounce)

function toggleGroup(key: string) {
  if (selectedGroupKeys.value.includes(key)) {
    selectedGroupKeys.value = selectedGroupKeys.value.filter((k) => k !== key)
    if (thresholdErrors.value[key]) {
      const nextErr = { ...thresholdErrors.value }
      delete nextErr[key]
      thresholdErrors.value = nextErr
    }
  } else {
    selectedGroupKeys.value = [...selectedGroupKeys.value, key]
  }
  formError.value = ''
}

function onThresholdInput(key: string) {
  if (thresholdErrors.value[key]) {
    const parsed = parseRatioInputToMicros(groupThresholds.value[key] ?? '')
    if (parsed.valid) {
      const nextErr = { ...thresholdErrors.value }
      delete nextErr[key]
      thresholdErrors.value = nextErr
    }
  }
  formError.value = ''
}

function validateSingleThreshold(key: string) {
  const parsed = parseRatioInputToMicros(groupThresholds.value[key] ?? '')
  thresholdErrors.value = {
    ...thresholdErrors.value,
    [key]: !parsed.valid,
  }
}

function selectAllFilteredGroups() {
  const next = new Set(selectedGroupKeys.value)
  for (const g of filteredGroups.value) {
    next.add(g.group_key)
  }
  selectedGroupKeys.value = Array.from(next)
  formError.value = ''
}

function clearSelectedGroups() {
  selectedGroupKeys.value = []
  thresholdErrors.value = {}
  formError.value = ''
}

function applyBatchThreshold() {
  const raw = batchThreshold.value.trim()
  const parsed = parseRatioInputToMicros(raw)
  if (!raw || !parsed.valid || !parsed.micros) {
    batchThresholdError.value = t('monitor.addDialog.thresholdInvalidInline')
    return
  }
  batchThresholdError.value = ''
  const next = { ...groupThresholds.value }
  const nextErr = { ...thresholdErrors.value }
  for (const key of selectedGroupKeys.value) {
    next[key] = raw
    delete nextErr[key]
  }
  groupThresholds.value = next
  thresholdErrors.value = nextErr
  formError.value = ''
}

function clearBatchThresholds() {
  batchThreshold.value = ''
  batchThresholdError.value = ''
  const next = { ...groupThresholds.value }
  const nextErr = { ...thresholdErrors.value }
  for (const key of selectedGroupKeys.value) {
    next[key] = ''
    delete nextErr[key]
  }
  groupThresholds.value = next
  thresholdErrors.value = nextErr
  formError.value = ''
}

function onMinDeltaInput() {
  if (minDeltaError.value) {
    minDeltaError.value = !parsePercentInputToBps(minDeltaPercent.value).valid
  }
  formError.value = ''
}

function validateMinDelta() {
  minDeltaError.value = !parsePercentInputToBps(minDeltaPercent.value).valid
}

function toggleChannel(id: string) {
  if (selectedChannelIds.value.includes(id)) {
    selectedChannelIds.value = selectedChannelIds.value.filter((x) => x !== id)
  } else {
    selectedChannelIds.value = [...selectedChannelIds.value, id]
  }
}

async function runPreview(announceToast: boolean) {
  const cleanHost = hostDetails.value.host
  const rawPath = ratioPath.value.trim()
  const proto = protocolChoice.value
  const isAuto = proto === PreviewProtocol.Auto
  const effectivePath = isAuto ? rawPath : rawPath || protocolDefaultPath(proto)

  if (!cleanHost) {
    previewLoading.value = false
    previewError.value = ''
    previewSummary.value = ''
    previewTargetKey.value = ''
    fetchedGroups.value = []
    selectedGroupKeys.value = []
    if (announceToast) formError.value = t('monitor.addDialog.errorHostRequired')
    return
  }

  if (effectivePath && !effectivePath.startsWith('/')) {
    previewLoading.value = false
    previewError.value = ''
    previewTargetKey.value = ''
    previewSummary.value = t('monitor.addDialog.hintInvalidPath')
    if (announceToast) formError.value = t('monitor.addDialog.errorPathInvalid')
    return
  }

  // Avoid firing premature requests on 1-2 character typos during auto-typing (输入未成形时不急于自动请求)
  if (!announceToast && !cleanHost.includes('.') && !cleanHost.includes(':')) {
    previewLoading.value = false
    previewError.value = ''
    previewTargetKey.value = ''
    previewSummary.value = ''
    return
  }

  const seq = ++fetchSeq
  const targetKey = buildPreviewTargetKey(cleanHost, protocolChoice.value, effectivePath, proxyMode.value)
  previewLoading.value = true
  previewError.value = ''
  previewSummary.value =
    isAuto && !effectivePath
      ? t('monitor.addDialog.hintLoadingAuto', { host: cleanHost })
      : t('monitor.addDialog.hintLoading', { host: cleanHost, path: effectivePath })

  try {
    const resp = await previewSite({
      host: cleanHost,
      protocol: protocolChoice.value,
      ...(effectivePath ? { ratio_path: effectivePath } : {}),
      ...(props.proxyConfigured ? { proxy_mode: proxyMode.value } : {}),
    })
    // Drop stale responses from superseded preview requests (丢弃过期响应防竞态)
    if (seq !== fetchSeq) return

    resolvedProtocol.value = resp.protocol
    resolvedPath.value = resp.ratio_path
    previewTargetKey.value = targetKey
    fetchedGroups.value = resp.groups

    const validKeys = new Set(resp.groups.map((g) => g.group_key))
    const preserved = selectedGroupKeys.value.filter((k) => validKeys.has(k))
    if (preserved.length > 0) {
      selectedGroupKeys.value = preserved
    } else {
      const autoCount = resp.groups.length <= 4 ? resp.groups.length : 3
      selectedGroupKeys.value = resp.groups.slice(0, autoCount).map((g) => g.group_key)
    }

    if (resp.groups.length === 0) {
      previewSummary.value = t('monitor.addDialog.hintEmptyGroups')
    } else if (isAuto && !resp.is_custom_path) {
      previewSummary.value =
        resp.protocol === Protocol.Sub2API
          ? t(
              'monitor.addDialog.hintSuccessAutoSub2api',
              {
                protocol: protocolLabel(resp.protocol),
                path: resp.ratio_path,
                count: resp.groups.length,
              },
              resp.groups.length,
            )
          : t(
              'monitor.addDialog.hintSuccessAuto',
              {
                protocol: protocolLabel(resp.protocol),
                path: resp.ratio_path,
                count: resp.groups.length,
              },
              resp.groups.length,
            )
    } else if (resp.is_custom_path) {
      previewSummary.value =
        resp.protocol === Protocol.Sub2API
          ? t(
              'monitor.addDialog.hintSuccessCustomSub2api',
              {
                path: resp.ratio_path,
                count: resp.groups.length,
              },
              resp.groups.length,
            )
          : t(
              'monitor.addDialog.hintSuccessCustom',
              {
                path: resp.ratio_path,
                count: resp.groups.length,
              },
              resp.groups.length,
            )
    } else {
      previewSummary.value =
        resp.protocol === Protocol.Sub2API
          ? t(
              'monitor.addDialog.hintSuccessDefaultSub2api',
              {
                protocol: protocolLabel(resp.protocol),
                path: resp.ratio_path,
                count: resp.groups.length,
              },
              resp.groups.length,
            )
          : t(
              'monitor.addDialog.hintSuccessDefault',
              {
                protocol: protocolLabel(resp.protocol),
                path: resp.ratio_path,
                count: resp.groups.length,
              },
              resp.groups.length,
            )
    }

    if (announceToast) {
      toast.success(
        t(
          'monitor.addDialog.refetchToast',
          { path: resp.ratio_path, count: resp.groups.length },
          resp.groups.length,
        ),
      )
    }
  } catch (e) {
    if (seq !== fetchSeq) return
    previewTargetKey.value = ''
    fetchedGroups.value = []
    selectedGroupKeys.value = []
    previewSummary.value = ''
    previewError.value = isApiError(e) ? e.message : String(e)
  } finally {
    if (seq === fetchSeq) previewLoading.value = false
  }
}

function schedulePreview(immediate = false, announceToast = false) {
  clearDebounce()
  if (immediate) {
    void runPreview(announceToast)
    return
  }
  debounceTimer = setTimeout(() => {
    debounceTimer = undefined
    void runPreview(false)
  }, 500)
}

function onHostInput() {
  formError.value = ''
  schedulePreview(false)
}

function onProtocolChange(next: PreviewProtocol) {
  protocolChoice.value = next
  ratioPath.value = next === PreviewProtocol.Auto ? '' : protocolDefaultPath(next)
  formError.value = ''
  if (hostDetails.value.host) {
    schedulePreview(true)
  }
}

function onProxyModeChange(next: ProxyMode) {
  proxyMode.value = next
  formError.value = ''
  if (hostDetails.value.host) {
    schedulePreview(true)
  }
}

function onPathInput() {
  formError.value = ''
  schedulePreview(false)
}

function resetDefaultPath() {
  ratioPath.value = defaultPath.value
  formError.value = ''
  if (hostDetails.value.host) {
    schedulePreview(true)
  }
}

async function submit() {
  if (!canSubmit.value) return
  const cleanHost = hostDetails.value.host
  const effectivePath = resolvedPath.value || ratioPath.value.trim() || defaultPath.value

  if (!cleanHost) {
    formError.value = t('monitor.addDialog.errorHostRequired')
    return
  }
  if (!effectivePath.startsWith('/')) {
    formError.value = t('monitor.addDialog.errorPathInvalid')
    return
  }

  const pickedSet = new Set(selectedGroupKeys.value)
  const pickedGroups = fetchedGroups.value.filter((g) => pickedSet.has(g.group_key))
  if (pickedGroups.length === 0) {
    formError.value = t('monitor.addDialog.errorGroupsRequired')
    return
  }

  const nextErr: Record<string, boolean> = {}
  const groups: FollowGroupInput[] = []
  let firstInvalidName = ''

  for (const g of pickedGroups) {
    const parsed = parseRatioInputToMicros(groupThresholds.value[g.group_key] ?? '')
    if (!parsed.valid) {
      nextErr[g.group_key] = true
      if (!firstInvalidName) firstInvalidName = g.name
      continue
    }
    groups.push({
      group_key: g.group_key,
      upstream_group_id: g.upstream_group_id || undefined,
      display_name: g.name,
      alert_threshold_micros: parsed.micros,
    })
  }

  thresholdErrors.value = nextErr
  if (firstInvalidName) {
    formError.value = t('monitor.addDialog.errorThresholdInvalid', { name: firstInvalidName })
    return
  }

  const cleanRemark = remark.value.trim()
  if (Array.from(cleanRemark).length > 64) {
    formError.value = t('monitor.addDialog.errorRemarkTooLong')
    return
  }

  const parsedMinDelta = parsePercentInputToBps(minDeltaPercent.value)
  minDeltaError.value = !parsedMinDelta.valid
  if (!parsedMinDelta.valid) {
    showNoiseConfig.value = true
    formError.value = t('monitor.addDialog.errorMinDeltaInvalid')
    return
  }

  const validChannelIds = new Set(props.channels.map((c) => c.id))
  const channelIds = selectedChannelIds.value.filter((id) => validChannelIds.has(id))

  formError.value = ''
  submitting.value = true
  try {
    const resp = await createFollow({
      host: cleanHost,
      protocol: resolvedProtocol.value,
      ratio_path: effectivePath,
      ...(props.proxyConfigured ? { proxy_mode: proxyMode.value } : {}),
      groups,
      channel_ids: channelIds,
      ...(cleanRemark ? { remark: cleanRemark } : {}),
      muted: muted.value,
      notify_only_increase: notifyOnlyIncrease.value,
      min_delta_bps: parsedMinDelta.bps,
      aggregate_alerts: aggregateAlerts.value,
    })
    toast.success(
      t('monitor.addDialog.createdToast', { host: resp.site.host, count: groups.length }, groups.length),
    )
    emit('created', resp.site)
    emit('close')
  } catch (e) {
    toast.error(e)
    formError.value = isApiError(e) ? e.message : String(e)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <BaseDialog
    :open="open"
    :title="t('monitor.addDialog.title')"
    :description="t('monitor.addDialog.desc')"
    width="md"
    close-on-mask
    @close="emit('close')"
  >
    <form id="add-site-form" class="flex flex-col gap-4" novalidate @submit.prevent="submit">
      <!-- Site Host / Full URL -->
      <div class="flex flex-col gap-1.5">
        <label class="text-sm font-semibold text-ink-secondary" for="rw-add-host">
          {{ t('monitor.addDialog.hostLabel') }}
        </label>
        <input
          id="rw-add-host"
          v-model="host"
          type="text"
          class="input font-mono text-base"
          :placeholder="t('monitor.addDialog.hostPlaceholder')"
          autocomplete="off"
          autocapitalize="none"
          spellcheck="false"
          @input="onHostInput"
        />
        <p v-if="hostDetails.stripped" class="text-sm text-primary-active" aria-live="polite">
          <span class="font-mono font-semibold">{{
            t('monitor.addDialog.detectedHost', { host: hostDetails.host })
          }}</span>
        </p>
      </div>

      <!-- Protocol (Auto / sub2api / newapi) -->
      <div class="flex flex-col gap-1.5">
        <span id="rw-add-proto-label" class="text-sm font-semibold text-ink-secondary">
          {{ t('monitor.addDialog.protocolLabel') }}
        </span>
        <div
          class="grid grid-cols-1 gap-2 sm:grid-cols-2"
          role="radiogroup"
          aria-labelledby="rw-add-proto-label"
        >
          <label
            v-for="p in PREVIEW_PROTOCOL_LIST"
            :key="p"
            class="relative flex cursor-pointer items-start gap-2.5 rounded-row border px-3.5 py-2.5 transition-colors"
            :class="[
              p === PreviewProtocol.Auto ? 'sm:col-span-2' : '',
              protocolChoice === p
                ? 'border-primary bg-primary-soft'
                : 'border-line-strong bg-surface hover:border-line-hover hover:bg-surface-subtle',
            ]"
          >
            <input
              type="radio"
              name="rw-protocol"
              :value="p"
              :checked="protocolChoice === p"
              class="sr-only"
              @change="onProtocolChange(p)"
            />
            <span
              class="rw-radio-ring mt-0.5"
              :class="{ 'rw-radio-ring-checked': protocolChoice === p }"
              aria-hidden="true"
            />
            <span class="flex min-w-0 flex-1 flex-col gap-0.5">
              <span
                class="text-sm leading-snug font-bold"
                :class="[
                  p === PreviewProtocol.Auto ? 'font-sans' : 'font-mono',
                  protocolChoice === p ? 'text-primary-active' : 'text-ink',
                ]"
              >
                {{ previewProtocolLabel(p) }}
              </span>
              <span
                class="text-sm leading-snug break-words text-muted"
                :class="{ 'font-mono': p !== PreviewProtocol.Auto }"
              >
                {{ previewProtocolHint(p) }}
              </span>
            </span>
          </label>
        </div>
      </div>

      <!-- Ratio Path -->
      <div class="flex flex-col gap-1.5">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="inline-flex items-center gap-2">
            <label class="text-sm font-semibold text-ink-secondary" for="rw-add-path">
              {{ t('monitor.addDialog.ratioPathLabel') }}
            </label>
            <span
              v-if="isCustomPath"
              class="inline-flex min-h-6 items-center rounded-badge border border-warning-border bg-warning-soft px-2 text-sm font-semibold text-warning-ink"
            >
              {{ t('monitor.addDialog.customBadge') }}
            </span>
          </span>
          <button v-if="isCustomPath" type="button" class="btn-link" @click="resetDefaultPath">
            {{ t('monitor.addDialog.resetDefault') }}
          </button>
        </div>

        <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
          <input
            id="rw-add-path"
            v-model="ratioPath"
            type="text"
            class="input min-w-0 flex-1 font-mono"
            :placeholder="defaultPath || t('monitor.addDialog.pathPlaceholderAuto')"
            autocomplete="off"
            spellcheck="false"
            @input="onPathInput"
          />
          <button
            type="button"
            class="btn btn-secondary shrink-0"
            :disabled="previewLoading"
            @click="schedulePreview(true, true)"
          >
            <RefreshCw class="size-4" :class="{ 'animate-spin': previewLoading }" aria-hidden="true" />
            <span>{{ t('monitor.addDialog.refetch') }}</span>
          </button>
        </div>

        <p
          class="flex items-center gap-2 text-sm"
          :class="previewLoading ? 'font-medium text-primary-active' : 'text-muted'"
          aria-live="polite"
        >
          <span>{{ previewSummary || t('monitor.addDialog.hintIdle') }}</span>
        </p>

        <div
          v-if="previewError"
          class="rounded-control border border-danger-border bg-danger-soft px-3 py-2 text-sm font-medium text-danger-ink"
          role="alert"
        >
          {{ previewError }}
        </div>
      </div>

      <!-- Optional Proxy Mode (shown only when global proxy is configured) -->
      <div v-if="proxyConfigured" class="flex flex-col gap-1.5">
        <span id="rw-add-proxy-label" class="text-sm font-semibold text-ink-secondary">
          {{ t('monitor.addDialog.proxyModeLabel') }}
        </span>
        <div class="grid grid-cols-3 gap-2" role="radiogroup" aria-labelledby="rw-add-proxy-label">
          <label
            v-for="mode in PROXY_MODE_LIST"
            :key="mode"
            class="flex min-h-10 cursor-pointer items-center justify-center gap-2 rounded-control border px-2.5 py-1.5 text-center text-sm font-semibold transition-colors"
            :class="
              proxyMode === mode
                ? 'border-primary bg-primary-soft text-primary-active'
                : 'border-line-strong bg-surface text-ink-secondary hover:bg-surface-hover hover:text-ink'
            "
          >
            <input
              type="radio"
              name="rw-add-proxy-mode"
              :value="mode"
              :checked="proxyMode === mode"
              class="sr-only"
              @change="onProxyModeChange(mode)"
            />
            <span class="truncate">{{ proxyModeLabel(mode) }}</span>
          </label>
        </div>
      </div>

      <!-- Optional Site Remark -->
      <div class="flex flex-col gap-1.5">
        <div class="flex items-center justify-between gap-2">
          <label class="text-sm font-semibold text-ink-secondary" for="rw-add-remark">
            {{ t('monitor.addDialog.remarkLabel') }}
          </label>
          <span v-if="remarkCharCount > 0" class="font-mono text-sm text-muted tabular-nums">
            {{ remarkCharCount }}/64
          </span>
        </div>
        <input
          id="rw-add-remark"
          v-model="remark"
          type="text"
          maxlength="64"
          class="input"
          :placeholder="t('monitor.addDialog.remarkPlaceholder')"
          autocomplete="off"
        />
      </div>

      <!-- Groups Selection + Search + Batch Threshold + Per-Group Upper Cap -->
      <div class="flex flex-col gap-2">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span id="rw-add-groups-label" class="text-sm font-semibold text-ink-secondary">
            {{ t('monitor.addDialog.groupsLabel') }}
          </span>
          <span v-if="fetchedGroups.length > 0" class="font-mono text-sm text-muted tabular-nums">
            {{
              t('monitor.addDialog.groupsSelectedSummary', {
                selected: selectedGroupKeys.length,
                total: fetchedGroups.length,
              })
            }}
          </span>
        </div>

        <div
          v-if="fetchedGroups.length === 0"
          class="rounded-row border border-dashed border-line-strong bg-surface-subtle px-4 py-4 text-center text-sm text-muted"
        >
          {{ t('monitor.addDialog.groupsEmpty') }}
        </div>

        <template v-else>
          <!-- Group Search & Bulk Selection / Threshold Bar -->
          <div class="flex flex-col gap-2 rounded-row border border-line bg-surface-subtle p-2.5">
            <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
              <div class="relative min-w-0 flex-1">
                <Search
                  class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted"
                  aria-hidden="true"
                />
                <input
                  v-model="groupSearchQuery"
                  type="search"
                  class="input min-h-9 pr-8 pl-8 text-sm [&::-webkit-search-cancel-button]:hidden"
                  :placeholder="t('monitor.addDialog.groupSearchPlaceholder')"
                  :aria-label="t('monitor.addDialog.groupSearchPlaceholder')"
                />
                <button
                  v-if="groupSearchQuery"
                  type="button"
                  class="absolute top-1/2 right-1.5 inline-grid size-6 -translate-y-1/2 cursor-pointer place-items-center rounded text-muted hover:text-ink"
                  :aria-label="t('monitor.feed.clearSearchAria')"
                  @click="groupSearchQuery = ''"
                >
                  <X class="size-3.5" aria-hidden="true" />
                </button>
              </div>
              <div class="flex shrink-0 flex-wrap items-center gap-1.5">
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :disabled="filteredGroups.length === 0"
                  @click="selectAllFilteredGroups"
                >
                  {{ t('monitor.addDialog.selectAllFiltered') }}
                </button>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :disabled="selectedGroupKeys.length === 0"
                  @click="clearSelectedGroups"
                >
                  {{ t('monitor.addDialog.clearSelection') }}
                </button>
              </div>
            </div>

            <div class="flex flex-wrap items-center gap-2 border-t border-line pt-2">
              <div class="inline-flex items-center gap-1.5">
                <input
                  v-model="batchThreshold"
                  type="text"
                  inputmode="decimal"
                  autocomplete="off"
                  spellcheck="false"
                  class="input min-h-9 w-28 font-mono text-sm"
                  :class="{ 'border-danger': !!batchThresholdError }"
                  :placeholder="t('monitor.addDialog.batchThresholdPlaceholder')"
                  :aria-label="t('monitor.addDialog.batchThresholdAria')"
                  @input="batchThresholdError = ''"
                />
                <span class="font-mono text-sm text-muted" aria-hidden="true">×</span>
              </div>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="selectedGroupKeys.length === 0"
                @click="applyBatchThreshold"
              >
                {{ t('monitor.addDialog.applyBatchThreshold') }}
              </button>
              <button
                type="button"
                class="btn btn-ghost btn-sm"
                :disabled="selectedGroupKeys.length === 0"
                @click="clearBatchThresholds"
              >
                {{ t('monitor.addDialog.clearBatchThreshold') }}
              </button>
              <span v-if="batchThresholdError" class="w-full text-sm text-danger-ink" role="alert">
                {{ batchThresholdError }}
              </span>
            </div>
          </div>

          <div
            v-if="filteredGroups.length === 0"
            class="rounded-row border border-dashed border-line-strong bg-surface-subtle px-4 py-4 text-center text-sm text-muted"
          >
            {{ t('monitor.addDialog.groupSearchEmpty') }}
          </div>

          <div
            v-else
            class="flex max-h-72 flex-col gap-2 overflow-y-auto overscroll-contain pr-0.5 transition-opacity"
            :class="{ 'pointer-events-none opacity-55': previewLoading }"
            role="group"
            aria-labelledby="rw-add-groups-label"
          >
            <div
              v-for="(g, idx) in filteredGroups"
              :key="g.group_key"
              class="flex flex-col rounded-row border transition-colors"
              :class="
                selectedGroupKeys.includes(g.group_key)
                  ? 'border-primary-border bg-primary-tint'
                  : 'border-line bg-surface hover:border-line-strong hover:bg-surface-subtle'
              "
            >
              <label class="flex min-h-10 cursor-pointer items-center gap-3 px-3 py-1.5">
                <input
                  type="checkbox"
                  class="rw-check"
                  :checked="selectedGroupKeys.includes(g.group_key)"
                  @change="toggleGroup(g.group_key)"
                />
                <span class="min-w-0 flex-1 text-sm font-medium break-words text-ink">{{ g.name }}</span>
                <span
                  class="shrink-0 font-mono text-sm font-semibold tabular-nums"
                  :class="
                    selectedGroupKeys.includes(g.group_key) ? 'text-primary-active' : 'text-ink-secondary'
                  "
                >
                  {{ formatRatioMicros(g.ratio_micros) }}
                </span>
              </label>

              <!-- Optional upper threshold input when selected (outside checkbox label to avoid click capture) -->
              <div
                v-if="selectedGroupKeys.includes(g.group_key)"
                class="flex flex-wrap items-center gap-2 border-t border-primary-border/60 px-3 py-2 pl-10"
              >
                <label
                  :for="`rw-add-threshold-${idx}`"
                  class="text-sm font-medium whitespace-nowrap text-ink-secondary"
                >
                  {{ t('monitor.addDialog.thresholdLabel') }}
                </label>
                <div class="inline-flex items-center gap-1.5">
                  <input
                    :id="`rw-add-threshold-${idx}`"
                    v-model="groupThresholds[g.group_key]"
                    type="text"
                    inputmode="decimal"
                    autocomplete="off"
                    spellcheck="false"
                    class="input min-h-9 w-28 font-mono text-sm"
                    :class="{ 'border-danger': thresholdErrors[g.group_key] }"
                    :aria-invalid="thresholdErrors[g.group_key] ? 'true' : undefined"
                    :placeholder="t('monitor.addDialog.thresholdPlaceholder')"
                    @input="onThresholdInput(g.group_key)"
                    @blur="validateSingleThreshold(g.group_key)"
                  />
                  <span class="font-mono text-sm text-muted" aria-hidden="true">×</span>
                </div>
                <span v-if="thresholdErrors[g.group_key]" class="text-sm text-danger-ink" role="alert">
                  {{ t('monitor.addDialog.thresholdInvalidInline') }}
                </span>
                <span v-else class="text-sm text-muted">
                  {{ t('monitor.addDialog.thresholdOptionalHint') }}
                </span>
              </div>
            </div>
          </div>
        </template>
      </div>

      <!-- Collapsible Alert Noise-Reduction Policy -->
      <div class="rounded-row border border-line bg-surface-subtle">
        <button
          type="button"
          class="flex w-full cursor-pointer items-center justify-between gap-2 px-3.5 py-2.5 text-left text-sm font-semibold text-ink-secondary hover:text-ink"
          :aria-expanded="showNoiseConfig"
          @click="showNoiseConfig = !showNoiseConfig"
        >
          <span class="flex min-w-0 flex-wrap items-center gap-2">
            <span>{{ t('monitor.noisePolicy.sectionToggle') }}</span>
            <span
              v-if="hasCustomNoisePolicy"
              class="inline-flex min-h-6 items-center rounded-badge border border-primary-border bg-primary-soft px-2 text-sm font-semibold text-primary-active"
            >
              {{ t('monitor.noisePolicy.customizedBadge') }}
            </span>
          </span>
          <ChevronDown
            class="size-4 shrink-0 transition-transform"
            :class="{ 'rotate-180': showNoiseConfig }"
            aria-hidden="true"
          />
        </button>

        <div v-if="showNoiseConfig" class="flex flex-col gap-3 border-t border-line px-3.5 py-3">
          <label class="flex cursor-pointer items-start justify-between gap-3">
            <span class="flex flex-col gap-0.5">
              <span class="text-sm font-semibold text-ink">{{ t('monitor.noisePolicy.mutedLabel') }}</span>
              <span class="text-sm text-muted">{{ t('monitor.noisePolicy.mutedHint') }}</span>
            </span>
            <input v-model="muted" type="checkbox" role="switch" class="rw-switch mt-0.5" />
          </label>

          <label class="flex cursor-pointer items-start justify-between gap-3">
            <span class="flex flex-col gap-0.5">
              <span class="text-sm font-semibold text-ink">
                {{ t('monitor.noisePolicy.onlyIncreaseLabel') }}
              </span>
              <span class="text-sm text-muted">{{ t('monitor.noisePolicy.onlyIncreaseHint') }}</span>
            </span>
            <input v-model="notifyOnlyIncrease" type="checkbox" role="switch" class="rw-switch mt-0.5" />
          </label>

          <div class="flex flex-col gap-1.5">
            <label class="text-sm font-semibold text-ink" for="rw-add-min-delta">
              {{ t('monitor.noisePolicy.minDeltaLabel') }}
            </label>
            <div class="flex flex-wrap items-center gap-2">
              <div class="inline-flex items-center gap-1.5">
                <input
                  id="rw-add-min-delta"
                  v-model="minDeltaPercent"
                  type="text"
                  inputmode="decimal"
                  autocomplete="off"
                  spellcheck="false"
                  class="input min-h-9 w-28 font-mono text-sm"
                  :class="{ 'border-danger': minDeltaError }"
                  :aria-invalid="minDeltaError ? 'true' : undefined"
                  :placeholder="t('monitor.noisePolicy.minDeltaPlaceholder')"
                  @input="onMinDeltaInput"
                  @blur="validateMinDelta"
                />
                <span class="font-mono text-sm text-muted" aria-hidden="true">%</span>
              </div>
              <span v-if="minDeltaError" class="text-sm text-danger-ink" role="alert">
                {{ t('monitor.noisePolicy.minDeltaError') }}
              </span>
              <span v-else class="text-sm text-muted">
                {{ t('monitor.noisePolicy.minDeltaHint') }}
              </span>
            </div>
          </div>

          <label class="flex cursor-pointer items-start justify-between gap-3">
            <span class="flex flex-col gap-0.5">
              <span class="text-sm font-semibold text-ink">
                {{ t('monitor.noisePolicy.aggregateLabel') }}
              </span>
              <span class="text-sm text-muted">{{ t('monitor.noisePolicy.aggregateHint') }}</span>
            </span>
            <input v-model="aggregateAlerts" type="checkbox" role="switch" class="rw-switch mt-0.5" />
          </label>

          <div
            class="rounded-lg border border-primary-border bg-primary-tint px-3 py-2 text-sm text-primary-active"
          >
            {{ t('monitor.noisePolicy.bypassNotice') }}
          </div>
        </div>
      </div>

      <!-- Alert Channels -->
      <div class="flex flex-col gap-1.5">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span id="rw-add-channels-label" class="text-sm font-semibold text-ink-secondary">
            {{ t('monitor.addDialog.channelsLabel') }}
          </span>
          <button type="button" class="btn-link" @click="emit('openChannels')">
            {{ t('monitor.addDialog.manageChannels') }}
          </button>
        </div>

        <div
          v-if="channels.length === 0"
          class="rounded-row border border-dashed border-line-strong bg-surface-subtle px-4 py-4 text-center text-sm text-muted"
        >
          {{ t('monitor.addDialog.channelsEmpty') }}
        </div>
        <div v-else class="flex flex-col gap-1.5" role="group" aria-labelledby="rw-add-channels-label">
          <label
            v-for="ch in channels"
            :key="ch.id"
            class="flex min-h-10 cursor-pointer items-center gap-2.5 rounded-row border px-3 py-1.5 transition-colors"
            :class="
              selectedChannelIds.includes(ch.id)
                ? 'border-primary-border bg-primary-tint'
                : 'border-line bg-surface-subtle hover:border-line-strong hover:bg-surface'
            "
          >
            <input
              type="checkbox"
              class="rw-check"
              :checked="selectedChannelIds.includes(ch.id)"
              @change="toggleChannel(ch.id)"
            />
            <span
              class="inline-flex min-h-6 shrink-0 items-center rounded-badge border px-2 text-sm font-semibold"
              :class="channelKindTone(ch.kind)"
            >
              {{ channelKindLabel(ch.kind) }}
            </span>
            <span class="min-w-0 flex-1 truncate text-sm font-semibold text-ink">{{ ch.name }}</span>
            <span
              class="shrink-0 text-sm whitespace-nowrap"
              :class="ch.enabled ? 'font-semibold text-success-ink' : 'font-medium text-muted'"
            >
              {{
                ch.enabled ? t('monitor.addDialog.channelEnabled') : t('monitor.addDialog.channelDisabled')
              }}
            </span>
          </label>
        </div>
      </div>

      <div
        v-if="formError"
        class="rounded-control border border-danger-border bg-danger-soft px-3 py-2 text-sm font-medium text-danger-ink"
        role="alert"
      >
        {{ formError }}
      </div>
    </form>

    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="submitting" @click="emit('close')">
        {{ t('common.cancel') }}
      </button>
      <button type="submit" form="add-site-form" class="btn btn-primary" :disabled="!canSubmit">
        {{ submitting ? t('monitor.addDialog.submitting') : t('monitor.addDialog.submit') }}
      </button>
    </template>
  </BaseDialog>
</template>
