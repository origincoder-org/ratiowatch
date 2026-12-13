<script setup lang="ts">
import { ChevronDown, RefreshCw, Trash2 } from 'lucide-vue-next'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ChannelItem } from '@/api/channels'
import { isApiError } from '@/api/client'
import {
  deleteFollow,
  updateFollow,
  updateFollowGroups,
  type FollowGroupInput,
  type FollowedGroupBrief,
  type FollowedSiteItem,
} from '@/api/follows'
import { previewSite, type PreviewGroupItem } from '@/api/sites'
import BaseDialog from '@/components/ui/BaseDialog.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import {
  GroupStatus,
  PROTOCOL_LIST,
  PROXY_MODE_LIST,
  Protocol,
  ProxyMode,
  channelKindLabel,
  channelKindTone,
  groupStatusLabel,
  groupStatusTone,
  isProxyMode,
  protocolBindHint,
  protocolDefaultPath,
  protocolLabel,
  protocolTone,
  proxyModeLabel,
} from '@/config/monitor'
import { formatRatioInputFromMicros, formatRatioMicros, parseRatioInputToMicros } from '@/lib/ratio'
import { useToast } from '@/stores/toast'

const props = withDefaults(
  defineProps<{
    open: boolean
    site: FollowedSiteItem | null
    channels: ChannelItem[]
    proxyConfigured?: boolean
  }>(),
  { proxyConfigured: false },
)

const emit = defineEmits<{
  close: []
  updated: [site: FollowedSiteItem]
  deleted: [siteId: string]
}>()

const { t } = useI18n()
const toast = useToast()

const liveGroups = ref<PreviewGroupItem[]>([])
const previewLoading = ref(false)
const previewFallback = ref(false)
const selectedGroupKeys = ref<string[]>([])
const groupThresholds = ref<Record<string, string>>({})
const thresholdErrors = ref<Record<string, boolean>>({})
const selectedChannelIds = ref<string[]>([])
const editProtocol = ref<Protocol>(Protocol.NewAPI)
const editRatioPath = ref('')
const editProxyMode = ref<ProxyMode>(ProxyMode.Auto)
const showSiteConfig = ref(false)
const rebindTargets = ref<Record<string, string>>({})

const formError = ref('')
const saving = ref(false)
const rebindingKey = ref<string | null>(null)
const deleteConfirmOpen = ref(false)
const deleting = ref(false)

let previewSeq = 0
let pathDebounceTimer: ReturnType<typeof setTimeout> | undefined

function protocolGroupPrefix(protocol: Protocol): string {
  return protocol === Protocol.Sub2API ? 'id:' : 'name:'
}

function isGroupKeyCompatible(groupKey: string, protocol: Protocol): boolean {
  return groupKey.startsWith(protocolGroupPrefix(protocol))
}

function clearPathDebounce() {
  if (pathDebounceTimer !== undefined) {
    clearTimeout(pathDebounceTimer)
    pathDebounceTimer = undefined
  }
}

interface MergedGroupRow {
  group_key: string
  upstream_group_id: number
  name: string
  ratio_micros: number
  previous_name: string
  is_missing: boolean
}

const protocolChanged = computed(() => !!props.site && editProtocol.value !== props.site.protocol)
const canRebindMissing = computed(() => props.site?.protocol === Protocol.NewAPI)

const missingGroups = computed<FollowedGroupBrief[]>(() =>
  protocolChanged.value
    ? []
    : (props.site?.followed_groups ?? []).filter((g) => g.status === GroupStatus.Missing),
)

const activeFollowedKeys = computed(
  () =>
    new Set(
      (props.site?.followed_groups ?? [])
        .filter((g) => g.status !== GroupStatus.Missing)
        .map((g) => g.group_key),
    ),
)

// Candidate groups for newapi rebind: present in latest snapshot and not actively followed (可供改绑的未关注候选分组)
const candidateGroups = computed<PreviewGroupItem[]>(() =>
  liveGroups.value.filter((g) => !activeFollowedKeys.value.has(g.group_key)),
)

const mergedGroups = computed<MergedGroupRow[]>(() => {
  const followedMap = new Map<string, FollowedGroupBrief>()
  for (const fg of props.site?.followed_groups ?? []) {
    if (isGroupKeyCompatible(fg.group_key, editProtocol.value)) {
      followedMap.set(fg.group_key, fg)
    }
  }

  const rows: MergedGroupRow[] = []
  const seen = new Set<string>()

  for (const g of liveGroups.value) {
    if (!isGroupKeyCompatible(g.group_key, editProtocol.value)) continue
    seen.add(g.group_key)
    const fg = followedMap.get(g.group_key)
    rows.push({
      group_key: g.group_key,
      upstream_group_id: g.upstream_group_id,
      name: g.name,
      ratio_micros: g.ratio_micros,
      previous_name: fg?.previous_name ?? '',
      is_missing: false,
    })
  }

  // Only retain existing followed rows that belong to the active protocol (切协议后不残留跨协议幽灵分组)
  for (const fg of followedMap.values()) {
    if (seen.has(fg.group_key)) continue
    rows.push({
      group_key: fg.group_key,
      upstream_group_id: fg.upstream_group_id,
      name: fg.display_name,
      ratio_micros: fg.today_ratio_micros,
      previous_name: fg.previous_name,
      is_missing: fg.status === GroupStatus.Missing,
    })
  }

  return rows
})

const editDefaultPath = computed(() => protocolDefaultPath(editProtocol.value))
const isEditCustomPath = computed(() => {
  const val = editRatioPath.value.trim()
  return val !== '' && val !== editDefaultPath.value
})

function initDefaultRebindTargets() {
  const firstCandidate = candidateGroups.value[0]?.group_key ?? ''
  const next: Record<string, string> = {}
  for (const mg of missingGroups.value) {
    const existing = rebindTargets.value[mg.group_key]
    const stillValid = existing && candidateGroups.value.some((c) => c.group_key === existing)
    next[mg.group_key] = stillValid ? existing : firstCandidate
  }
  rebindTargets.value = next
}

// Keep rebind dropdown targets valid after sequential rebinds or live preview updates (连续改绑或预览更新后自动重置失效候选目标)
watch([candidateGroups, missingGroups], () => {
  initDefaultRebindTargets()
})

async function fetchLatestGroups(
  site: FollowedSiteItem,
  protocolOverride?: Protocol,
  pathOverride?: string,
  proxyOverride?: ProxyMode,
) {
  const targetProtocol = protocolOverride ?? editProtocol.value
  const targetPath = (pathOverride ?? editRatioPath.value).trim() || protocolDefaultPath(targetProtocol)
  const targetProxyMode = proxyOverride ?? editProxyMode.value
  if (!targetPath.startsWith('/')) return

  const seq = ++previewSeq
  previewLoading.value = true
  previewFallback.value = false
  try {
    const resp = await previewSite({
      host: site.host,
      protocol: targetProtocol,
      ratio_path: targetPath,
      ...(props.proxyConfigured ? { proxy_mode: targetProxyMode } : {}),
    })
    if (seq !== previewSeq) return
    liveGroups.value = resp.groups
    selectedGroupKeys.value = selectedGroupKeys.value.filter((k) => isGroupKeyCompatible(k, targetProtocol))
    if (targetProtocol !== site.protocol && selectedGroupKeys.value.length === 0 && resp.groups.length > 0) {
      const autoCount = resp.groups.length <= 4 ? resp.groups.length : 3
      selectedGroupKeys.value = resp.groups.slice(0, autoCount).map((g) => g.group_key)
    }
  } catch {
    if (seq !== previewSeq) return
    previewFallback.value = true
    // Only fall back to cached latest_groups when protocol matches to avoid cross-protocol leakage (仅同协议允许回退缓存快照)
    liveGroups.value = targetProtocol === site.protocol ? site.latest_groups : []
  } finally {
    if (seq === previewSeq) {
      previewLoading.value = false
      initDefaultRebindTargets()
    }
  }
}

function hydrateFromSite(site: FollowedSiteItem, fetchLive: boolean) {
  clearPathDebounce()
  formError.value = ''
  selectedGroupKeys.value = site.followed_groups.map((g) => g.group_key)
  const nextThresholds: Record<string, string> = {}
  for (const fg of site.followed_groups) {
    nextThresholds[fg.group_key] = formatRatioInputFromMicros(fg.alert_threshold_micros)
  }
  groupThresholds.value = nextThresholds
  thresholdErrors.value = {}
  selectedChannelIds.value = [...site.channel_ids]
  editProtocol.value = site.protocol
  editRatioPath.value = site.ratio_path
  editProxyMode.value = isProxyMode(site.proxy_mode) ? site.proxy_mode : ProxyMode.Auto
  liveGroups.value = site.latest_groups
  initDefaultRebindTargets()
  if (fetchLive) void fetchLatestGroups(site, site.protocol, site.ratio_path, editProxyMode.value)
}

watch(
  () => [props.open, props.site?.id] as const,
  ([isOpen]) => {
    if (!isOpen || !props.site) {
      clearPathDebounce()
      previewSeq++
      deleteConfirmOpen.value = false
      return
    }
    showSiteConfig.value = false
    hydrateFromSite(props.site, true)
  },
  { immediate: true },
)

onBeforeUnmount(clearPathDebounce)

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

function onEditProxyModeChange(next: ProxyMode) {
  editProxyMode.value = next
  formError.value = ''
  if (props.site) {
    void fetchLatestGroups(props.site, editProtocol.value, editRatioPath.value, next)
  }
}

function toggleChannel(id: string) {
  if (selectedChannelIds.value.includes(id)) {
    selectedChannelIds.value = selectedChannelIds.value.filter((x) => x !== id)
  } else {
    selectedChannelIds.value = [...selectedChannelIds.value, id]
  }
}

function onEditProtocolChange(next: Protocol) {
  clearPathDebounce()
  editProtocol.value = next
  const nextPath = protocolDefaultPath(next)
  editRatioPath.value = nextPath
  formError.value = ''
  // Drop selections incompatible with the new protocol prefix and immediately load fresh groups (清空跨协议旧勾选并立拉新协议分组)
  selectedGroupKeys.value = selectedGroupKeys.value.filter((k) => isGroupKeyCompatible(k, next))
  if (props.site && next === props.site.protocol && selectedGroupKeys.value.length === 0) {
    selectedGroupKeys.value = props.site.followed_groups.map((g) => g.group_key)
  }
  liveGroups.value = liveGroups.value.filter((g) => isGroupKeyCompatible(g.group_key, next))
  if (props.site) {
    void fetchLatestGroups(props.site, next, nextPath)
  }
}

function onEditPathInput() {
  clearPathDebounce()
  formError.value = ''
  const site = props.site
  const nextPath = editRatioPath.value.trim() || editDefaultPath.value
  if (!site || !nextPath.startsWith('/')) return
  pathDebounceTimer = setTimeout(() => {
    pathDebounceTimer = undefined
    if (props.site) void fetchLatestGroups(props.site, editProtocol.value, nextPath)
  }, 500)
}

function resetEditDefaultPath() {
  clearPathDebounce()
  editRatioPath.value = editDefaultPath.value
  formError.value = ''
  if (props.site) {
    void fetchLatestGroups(props.site, editProtocol.value, editDefaultPath.value)
  }
}

function selectedCandidateFor(missingKey: string): PreviewGroupItem | undefined {
  const targetKey = rebindTargets.value[missingKey]
  if (targetKey) {
    const matched = candidateGroups.value.find((c) => c.group_key === targetKey)
    if (matched) return matched
  }
  return candidateGroups.value[0]
}

async function handleRebind(mg: FollowedGroupBrief) {
  const site = props.site
  const target = selectedCandidateFor(mg.group_key)
  if (!site || site.protocol !== Protocol.NewAPI || !target || rebindingKey.value) return

  rebindingKey.value = mg.group_key
  formError.value = ''
  try {
    // Keep all other watched groups and replace the missing source key with the rebound target
    // (保留其余已关注分组，并用目标候选分组替代原缺失分组)
    const nextMap = new Map<string, FollowGroupInput>()
    for (const fg of site.followed_groups) {
      if (fg.group_key === mg.group_key) continue
      nextMap.set(fg.group_key, {
        group_key: fg.group_key,
        upstream_group_id: fg.upstream_group_id || undefined,
        display_name: fg.display_name,
        alert_threshold_micros: fg.alert_threshold_micros > 0 ? fg.alert_threshold_micros : null,
      })
    }
    nextMap.set(target.group_key, {
      group_key: target.group_key,
      upstream_group_id: target.upstream_group_id || undefined,
      display_name: target.name,
      alert_threshold_micros: mg.alert_threshold_micros > 0 ? mg.alert_threshold_micros : null,
    })

    const resp = await updateFollowGroups(site.id, {
      groups: Array.from(nextMap.values()),
      rebinds: [
        {
          from_group_key: mg.group_key,
          to_group_key: target.group_key,
          to_display_name: target.name,
        },
      ],
    })

    toast.success(t('monitor.editDialog.rebindSuccess', { from: mg.display_name, to: target.name }))
    hydrateFromSite(resp.site, false)
    emit('updated', resp.site)
  } catch (e) {
    toast.error(e)
    formError.value = isApiError(e) ? e.message : String(e)
  } finally {
    rebindingKey.value = null
  }
}

async function handleRemoveMissing(mg: FollowedGroupBrief) {
  const site = props.site
  if (!site || rebindingKey.value) return
  const remaining: FollowGroupInput[] = site.followed_groups
    .filter((fg) => fg.group_key !== mg.group_key)
    .map((fg) => ({
      group_key: fg.group_key,
      upstream_group_id: fg.upstream_group_id || undefined,
      display_name: fg.display_name,
      alert_threshold_micros: fg.alert_threshold_micros > 0 ? fg.alert_threshold_micros : null,
    }))
  if (remaining.length === 0) {
    formError.value = t('monitor.editDialog.errorGroupsRequired')
    return
  }

  rebindingKey.value = mg.group_key
  formError.value = ''
  try {
    const resp = await updateFollowGroups(site.id, { groups: remaining })
    toast.success(t('monitor.editDialog.removedMissingToast', { name: mg.display_name }))
    hydrateFromSite(resp.site, false)
    emit('updated', resp.site)
  } catch (e) {
    toast.error(e)
    formError.value = isApiError(e) ? e.message : String(e)
  } finally {
    rebindingKey.value = null
  }
}

function sameStringSet(a: string[], b: string[]): boolean {
  if (a.length !== b.length) return false
  const setB = new Set(b)
  return a.every((x) => setB.has(x))
}

async function save() {
  const site = props.site
  if (!site || saving.value || (protocolChanged.value && previewLoading.value)) return

  const effectivePath = editRatioPath.value.trim() || editDefaultPath.value
  if (!effectivePath.startsWith('/')) {
    formError.value = t('monitor.editDialog.errorPathInvalid')
    return
  }

  const pickedSet = new Set(selectedGroupKeys.value)
  const pickedRows = mergedGroups.value.filter(
    (g) => pickedSet.has(g.group_key) && isGroupKeyCompatible(g.group_key, editProtocol.value),
  )

  if (pickedRows.length === 0) {
    formError.value = t('monitor.editDialog.errorGroupsRequired')
    return
  }

  const nextErr: Record<string, boolean> = {}
  const groups: FollowGroupInput[] = []
  let firstInvalidName = ''

  for (const g of pickedRows) {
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

  const validChannelIds = new Set(props.channels.map((c) => c.id))
  const nextChannelIds = selectedChannelIds.value.filter((id) => validChannelIds.has(id))
  const channelsChanged = !sameStringSet(nextChannelIds, site.channel_ids)
  const currentSiteProxy = isProxyMode(site.proxy_mode) ? site.proxy_mode : ProxyMode.Auto
  const proxyModeChanged = props.proxyConfigured && editProxyMode.value !== currentSiteProxy
  const siteMetaChanged =
    editProtocol.value !== site.protocol ||
    effectivePath !== site.ratio_path ||
    channelsChanged ||
    proxyModeChanged

  saving.value = true
  formError.value = ''
  try {
    let latestSite = site
    if (siteMetaChanged) {
      const metaResp = await updateFollow(site.id, {
        protocol: editProtocol.value,
        ratio_path: effectivePath,
        ...(props.proxyConfigured ? { proxy_mode: editProxyMode.value } : {}),
        channel_ids: nextChannelIds,
        update_channels: true,
      })
      latestSite = metaResp.site
    }

    const groupsResp = await updateFollowGroups(site.id, { groups })
    latestSite = groupsResp.site

    toast.success(t('monitor.editDialog.savedToast', { host: latestSite.host }))
    emit('updated', latestSite)
    emit('close')
  } catch (e) {
    toast.error(e)
    formError.value = isApiError(e) ? e.message : String(e)
  } finally {
    saving.value = false
  }
}

async function confirmDelete() {
  const site = props.site
  if (!site || deleting.value) return
  deleting.value = true
  try {
    await deleteFollow(site.id)
    toast.success(t('monitor.sites.deletedToast', { host: site.host }))
    deleteConfirmOpen.value = false
    emit('deleted', site.id)
    emit('close')
  } catch (e) {
    toast.error(e)
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <BaseDialog
    :open="open && !!site"
    :title="t('monitor.editDialog.title')"
    :description="t('monitor.editDialog.desc')"
    width="md"
    close-on-mask
    @close="emit('close')"
  >
    <form v-if="site" id="edit-groups-form" class="flex flex-col gap-4" novalidate @submit.prevent="save">
      <!-- Site Meta Banner -->
      <div
        class="flex flex-wrap items-center justify-between gap-2 rounded-row border border-line bg-surface-subtle px-3.5 py-2.5 text-sm"
      >
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <span
            class="inline-flex min-h-6 items-center rounded-md border px-2 font-mono text-sm font-semibold"
            :class="protocolTone(site.protocol)"
          >
            {{ protocolLabel(site.protocol) }}
          </span>
          <span class="font-mono font-semibold break-all text-ink">{{ site.host }}</span>
        </div>
        <span class="text-sm text-muted">{{ protocolBindHint(site.protocol) }}</span>
      </div>

      <!-- Preview Loading / Fallback Banner -->
      <div
        v-if="previewLoading"
        class="flex items-center gap-2 text-sm font-medium text-primary-active"
        aria-live="polite"
      >
        <RefreshCw class="size-4 animate-spin" aria-hidden="true" />
        <span>{{ t('monitor.editDialog.loadingPreview') }}</span>
      </div>
      <div
        v-else-if="previewFallback"
        class="rounded-control border border-warning-border bg-warning-soft px-3 py-2 text-sm text-warning-ink"
      >
        {{ t('monitor.editDialog.previewFallback') }}
      </div>

      <!-- Missing Groups Box: newapi supports 1-click rebind; sub2api shows delisted notice only -->
      <div
        v-for="mg in missingGroups"
        :key="mg.group_key"
        class="flex flex-col gap-2.5 rounded-row border border-warning-border bg-warning-soft p-3.5"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-sm font-bold text-warning-ink">
            {{
              canRebindMissing ? t('monitor.editDialog.rebindTitle') : t('monitor.editDialog.delistedTitle')
            }}
          </span>
          <span
            class="inline-flex min-h-6 items-center rounded-badge border px-2 text-sm font-semibold"
            :class="groupStatusTone(mg.status)"
          >
            {{ canRebindMissing ? groupStatusLabel(mg.status) : t('monitor.feed.delistedBadge') }}
          </span>
        </div>

        <p class="text-sm leading-relaxed text-ink-secondary">
          {{
            canRebindMissing
              ? candidateGroups.length > 0
                ? t('monitor.editDialog.rebindDesc', { name: mg.display_name, path: site.ratio_path })
                : t('monitor.editDialog.rebindNoCandidate', { name: mg.display_name, path: site.ratio_path })
              : t('monitor.editDialog.delistedDesc', { name: mg.display_name, path: site.ratio_path })
          }}
        </p>

        <div v-if="canRebindMissing && candidateGroups.length > 1" class="flex flex-col gap-1">
          <label class="text-sm font-semibold text-ink-secondary" :for="`rebind-sel-${mg.id}`">
            {{ t('monitor.editDialog.rebindSelectLabel') }}
          </label>
          <select :id="`rebind-sel-${mg.id}`" v-model="rebindTargets[mg.group_key]" class="input rw-select">
            <option v-for="c in candidateGroups" :key="c.group_key" :value="c.group_key">
              {{ c.name }} ({{ formatRatioMicros(c.ratio_micros) }})
            </option>
          </select>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <button
            v-if="canRebindMissing && selectedCandidateFor(mg.group_key)"
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="rebindingKey === mg.group_key"
            @click="handleRebind(mg)"
          >
            {{
              rebindingKey === mg.group_key
                ? t('monitor.editDialog.rebindBusy')
                : t('monitor.editDialog.rebindBtn', {
                    name: selectedCandidateFor(mg.group_key)?.name ?? '',
                  })
            }}
          </button>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="rebindingKey === mg.group_key"
            @click="handleRemoveMissing(mg)"
          >
            {{ t('monitor.editDialog.removeMissingBtn') }}
          </button>
        </div>
      </div>

      <!-- Available Groups Checkboxes -->
      <div class="flex flex-col gap-1.5">
        <span id="rw-edit-groups-label" class="text-sm font-semibold text-ink-secondary">
          {{ t('monitor.editDialog.groupsLabel') }}
        </span>
        <div
          v-if="mergedGroups.length === 0"
          class="rounded-row border border-dashed border-line-strong bg-surface-subtle px-4 py-4 text-center text-sm text-muted"
        >
          {{ t('monitor.editDialog.groupsEmpty') }}
        </div>
        <div v-else class="flex flex-col gap-2" role="group" aria-labelledby="rw-edit-groups-label">
          <div
            v-for="(g, idx) in mergedGroups"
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
              <span class="flex min-w-0 flex-1 flex-wrap items-center gap-2">
                <span class="text-sm font-medium break-words text-ink">{{ g.name }}</span>
                <span
                  v-if="g.previous_name"
                  class="inline-flex min-h-6 items-center rounded-md border border-dashed border-line-strong bg-surface-subtle px-2 text-sm text-muted"
                >
                  {{ t('monitor.feed.prevName', { name: g.previous_name }) }}
                </span>
                <span
                  v-if="g.is_missing"
                  class="inline-flex min-h-6 items-center rounded-badge border px-2 text-sm font-semibold"
                  :class="groupStatusTone(GroupStatus.Missing)"
                >
                  {{
                    editProtocol === Protocol.Sub2API
                      ? t('monitor.feed.delistedBadge')
                      : groupStatusLabel(GroupStatus.Missing)
                  }}
                </span>
              </span>
              <span
                class="shrink-0 font-mono text-sm font-semibold tabular-nums"
                :class="
                  selectedGroupKeys.includes(g.group_key) ? 'text-primary-active' : 'text-ink-secondary'
                "
              >
                {{ formatRatioMicros(g.ratio_micros) }}
              </span>
            </label>

            <!-- Optional upper threshold input when selected -->
            <div
              v-if="selectedGroupKeys.includes(g.group_key)"
              class="flex flex-wrap items-center gap-2 border-t border-primary-border/60 px-3 py-2 pl-10"
            >
              <label
                :for="`rw-edit-threshold-${idx}`"
                class="text-sm font-medium whitespace-nowrap text-ink-secondary"
              >
                {{ t('monitor.addDialog.thresholdLabel') }}
              </label>
              <div class="inline-flex items-center gap-1.5">
                <input
                  :id="`rw-edit-threshold-${idx}`"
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
      </div>

      <!-- Bound Alert Channels -->
      <div class="flex flex-col gap-1.5">
        <span id="rw-edit-channels-label" class="text-sm font-semibold text-ink-secondary">
          {{ t('monitor.editDialog.channelsLabel') }}
        </span>
        <div
          v-if="channels.length === 0"
          class="rounded-row border border-dashed border-line-strong bg-surface-subtle px-3 py-3 text-center text-sm text-muted"
        >
          {{ t('monitor.editDialog.channelsEmpty') }}
        </div>
        <div v-else class="flex flex-col gap-1.5" role="group" aria-labelledby="rw-edit-channels-label">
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

      <!-- Collapsible Site Protocol & Path Settings -->
      <div class="rounded-row border border-line bg-surface-subtle">
        <button
          type="button"
          class="flex w-full cursor-pointer items-center justify-between gap-2 px-3.5 py-2.5 text-left text-sm font-semibold text-ink-secondary hover:text-ink"
          :aria-expanded="showSiteConfig"
          @click="showSiteConfig = !showSiteConfig"
        >
          <span class="flex min-w-0 flex-wrap items-center gap-2">
            <span>
              {{
                proxyConfigured
                  ? t('monitor.editDialog.siteConfigToggleWithProxy')
                  : t('monitor.editDialog.siteConfigToggle')
              }}
            </span>
            <span
              v-if="proxyConfigured && editProxyMode !== ProxyMode.Auto"
              class="inline-flex min-h-6 items-center rounded-badge border border-primary-border bg-primary-soft px-2 text-sm font-semibold text-primary-active"
            >
              {{ proxyModeLabel(editProxyMode) }}
            </span>
          </span>
          <ChevronDown
            class="size-4 shrink-0 transition-transform"
            :class="{ 'rotate-180': showSiteConfig }"
            aria-hidden="true"
          />
        </button>

        <div v-if="showSiteConfig" class="flex flex-col gap-3 border-t border-line px-3.5 py-3">
          <div class="flex flex-col gap-1.5">
            <span class="text-sm font-semibold text-ink-secondary">
              {{ t('monitor.editDialog.protocolLabel') }}
            </span>
            <div class="grid grid-cols-2 gap-2">
              <label
                v-for="p in PROTOCOL_LIST"
                :key="p"
                class="flex cursor-pointer items-center gap-2 rounded-control border px-3 py-2 text-sm font-semibold transition-colors"
                :class="
                  editProtocol === p
                    ? 'border-primary bg-primary-soft text-primary-active'
                    : 'border-line-strong bg-surface text-ink-secondary hover:bg-surface-hover'
                "
              >
                <input
                  type="radio"
                  name="rw-edit-protocol"
                  :value="p"
                  :checked="editProtocol === p"
                  class="sr-only"
                  @change="onEditProtocolChange(p)"
                />
                <span class="font-mono">{{ protocolLabel(p) }}</span>
              </label>
            </div>
          </div>

          <div class="flex flex-col gap-1.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="inline-flex items-center gap-2">
                <label class="text-sm font-semibold text-ink-secondary" for="rw-edit-path">
                  {{ t('monitor.editDialog.ratioPathLabel') }}
                </label>
                <span
                  v-if="isEditCustomPath"
                  class="inline-flex min-h-6 items-center rounded-badge border border-warning-border bg-warning-soft px-2 text-sm font-semibold text-warning-ink"
                >
                  {{ t('monitor.editDialog.customBadge') }}
                </span>
              </span>
              <button v-if="isEditCustomPath" type="button" class="btn-link" @click="resetEditDefaultPath">
                {{ t('monitor.editDialog.resetDefault') }}
              </button>
            </div>
            <input
              id="rw-edit-path"
              v-model="editRatioPath"
              type="text"
              class="input font-mono"
              :placeholder="editDefaultPath"
              autocomplete="off"
              spellcheck="false"
              @input="onEditPathInput"
            />
          </div>

          <!-- Optional Proxy Mode (shown only when global proxy is configured) -->
          <div v-if="proxyConfigured" class="flex flex-col gap-1.5">
            <span id="rw-edit-proxy-label" class="text-sm font-semibold text-ink-secondary">
              {{ t('monitor.editDialog.proxyModeLabel') }}
            </span>
            <div class="grid grid-cols-3 gap-2" role="radiogroup" aria-labelledby="rw-edit-proxy-label">
              <label
                v-for="mode in PROXY_MODE_LIST"
                :key="mode"
                class="flex min-h-10 cursor-pointer items-center justify-center rounded-control border px-2.5 py-1.5 text-center text-sm font-semibold transition-colors"
                :class="
                  editProxyMode === mode
                    ? 'border-primary bg-primary-soft text-primary-active'
                    : 'border-line-strong bg-surface text-ink-secondary hover:bg-surface-hover hover:text-ink'
                "
              >
                <input
                  type="radio"
                  name="rw-edit-proxy-mode"
                  :value="mode"
                  :checked="editProxyMode === mode"
                  class="sr-only"
                  @change="onEditProxyModeChange(mode)"
                />
                <span class="truncate">{{ proxyModeLabel(mode) }}</span>
              </label>
            </div>
          </div>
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

    <template #footer-left>
      <button
        type="button"
        class="btn btn-danger-ghost btn-sm"
        :disabled="saving || deleting"
        @click="deleteConfirmOpen = true"
      >
        <Trash2 class="size-4" aria-hidden="true" />
        <span>{{ t('monitor.editDialog.unfollowBtn') }}</span>
      </button>
    </template>

    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="saving" @click="emit('close')">
        {{ t('common.cancel') }}
      </button>
      <button
        type="submit"
        form="edit-groups-form"
        class="btn btn-primary"
        :disabled="saving || (protocolChanged && previewLoading)"
      >
        {{ saving ? t('monitor.editDialog.savingBtn') : t('monitor.editDialog.saveBtn') }}
      </button>
    </template>
  </BaseDialog>

  <ConfirmDialog
    :open="deleteConfirmOpen"
    :title="t('monitor.sites.unfollowTitle')"
    :description="t('monitor.sites.unfollowDesc', { host: site?.host ?? '' })"
    :confirm-text="t('monitor.sites.unfollowConfirm')"
    danger
    :busy="deleting"
    @close="deleteConfirmOpen = false"
    @confirm="confirmDelete"
  />
</template>
