<script setup lang="ts">
import { ExternalLink, FileText, RefreshCw, ShieldAlert } from 'lucide-vue-next'
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  generateAdminReport,
  handleAdminAppeal,
  listAdminAppeals,
  listAdminReports,
  updateAdminReportStatus,
  type AdminAppealItem,
  type AdminMonthlyReportItem,
} from '@/api/admin'
import BaseDialog from '@/components/ui/BaseDialog.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import {
  PublicAppealStatus,
  PublicReportStatus,
  isValidMonthKey,
  publicAppealStatusLabel,
  publicAppealStatusTone,
  publicAppealTypeLabel,
  publicAppealTypeTone,
  publicReportStatusLabel,
  publicReportStatusTone,
  recentBeijingMonths,
} from '@/config/admin'
import { SiteLanguage } from '@/config/locale'
import { currentLanguage } from '@/i18n'
import { formatTime } from '@/lib/format'
import { useToast } from '@/stores/toast'

const emit = defineEmits<{
  'pending-count': [count: number]
}>()

const { t } = useI18n()
const toast = useToast()

// Appeals state (申诉队列状态)
type AppealFilter = 'all' | PublicAppealStatus
const appealFilter = ref<AppealFilter>('all')
const appeals = ref<AdminAppealItem[]>([])
const loadingAppeals = ref(true)

// Handle appeal modal state (申诉处理弹窗状态)
type HandleActionMode = 'accept-block' | 'accept' | 'reject'
const handlingTarget = ref<{ appeal: AdminAppealItem; mode: HandleActionMode } | null>(null)
const handleNoteInput = ref('')
const handleNoteError = ref('')
const handleSubmitting = ref(false)

// Monthly reports state (月度调价观察报告状态)
const monthOptions = recentBeijingMonths(12)
const selectedMonth = ref(monthOptions[0] ?? '2026-12')
const reports = ref<AdminMonthlyReportItem[]>([])
const loadingReports = ref(true)
const generatingReport = ref(false)

const togglingReport = ref<{ report: AdminMonthlyReportItem; nextStatus: PublicReportStatus } | null>(null)
const togglingBusy = ref(false)

const isChinese = computed(() => currentLanguage() === SiteLanguage.Chinese)

function reportPublicHref(monthKey: string): string {
  const encoded = encodeURIComponent(monthKey)
  return isChinese.value ? `/reports/${encoded}` : `/en/reports/${encoded}`
}

async function loadAppeals() {
  loadingAppeals.value = true
  try {
    const resp = await listAdminAppeals({
      status: appealFilter.value === 'all' ? undefined : appealFilter.value,
      page: 1,
      page_size: 50,
    })
    appeals.value = resp.items ?? []
    const pendingCount =
      typeof resp.pending_count === 'number'
        ? resp.pending_count
        : appeals.value.filter((a) => a.status === PublicAppealStatus.Pending).length
    emit('pending-count', pendingCount)
  } catch (e) {
    toast.error(e)
  } finally {
    loadingAppeals.value = false
  }
}

async function loadReports() {
  loadingReports.value = true
  try {
    const resp = await listAdminReports()
    reports.value = resp.items ?? []
  } catch (e) {
    toast.error(e)
  } finally {
    loadingReports.value = false
  }
}

async function reloadAll() {
  await Promise.all([loadAppeals(), loadReports()])
}

onMounted(() => {
  void reloadAll()
})

watch(appealFilter, () => {
  void loadAppeals()
})

function openHandleDialog(appeal: AdminAppealItem, mode: HandleActionMode) {
  handlingTarget.value = { appeal, mode }
  handleNoteInput.value = ''
  handleNoteError.value = ''
}

function closeHandleDialog() {
  if (handleSubmitting.value) return
  handlingTarget.value = null
  handleNoteError.value = ''
}

const handleDialogTitle = computed(() => {
  const mode = handlingTarget.value?.mode
  if (mode === 'accept-block') return t('admin.appeals.dialogTitleAcceptBlock')
  if (mode === 'accept') return t('admin.appeals.dialogTitleAccept')
  return t('admin.appeals.dialogTitleReject')
})

async function submitHandleAppeal() {
  const target = handlingTarget.value
  if (!target || handleSubmitting.value) return
  const note = handleNoteInput.value.trim()
  if (!note) {
    handleNoteError.value = t('admin.appeals.handleNoteRequired')
    return
  }
  handleNoteError.value = ''
  handleSubmitting.value = true
  try {
    const status = target.mode === 'reject' ? PublicAppealStatus.Rejected : PublicAppealStatus.Accepted
    const blockSite = target.mode === 'accept-block'
    await handleAdminAppeal(target.appeal.id, {
      status,
      handle_note: note,
      block_site: blockSite,
    })
    if (blockSite) {
      toast.success(t('admin.appeals.toastAcceptedBlocked', { host: target.appeal.host }))
    } else if (status === PublicAppealStatus.Accepted) {
      toast.success(t('admin.appeals.toastAccepted', { host: target.appeal.host }))
    } else {
      toast.success(t('admin.appeals.toastRejected', { host: target.appeal.host }))
    }
    handlingTarget.value = null
    await loadAppeals()
  } catch (e) {
    toast.error(e)
  } finally {
    handleSubmitting.value = false
  }
}

async function handleGenerateReport() {
  if (generatingReport.value) return
  const month = selectedMonth.value.trim()
  if (!isValidMonthKey(month)) {
    toast.error(t('admin.reports.invalidMonth'))
    return
  }
  generatingReport.value = true
  try {
    await generateAdminReport(month)
    toast.success(t('admin.reports.generatedToast', { month }))
    await loadReports()
  } catch (e) {
    toast.error(e)
  } finally {
    generatingReport.value = false
  }
}

function requestToggleReportStatus(report: AdminMonthlyReportItem) {
  const nextStatus =
    report.status === PublicReportStatus.Published ? PublicReportStatus.Draft : PublicReportStatus.Published
  togglingReport.value = { report, nextStatus }
}

async function confirmToggleReportStatus() {
  const target = togglingReport.value
  if (!target || togglingBusy.value) return
  togglingBusy.value = true
  try {
    await updateAdminReportStatus(target.report.month_key, target.nextStatus)
    toast.success(
      target.nextStatus === PublicReportStatus.Published
        ? t('admin.reports.publishedToast', { month: target.report.month_key })
        : t('admin.reports.revertedToast', { month: target.report.month_key }),
    )
    togglingReport.value = null
    await loadReports()
  } catch (e) {
    toast.error(e)
  } finally {
    togglingBusy.value = false
  }
}

defineExpose({ reload: reloadAll })
</script>

<template>
  <section class="flex flex-col gap-5" :aria-label="t('admin.tabs.appeals')">
    <!-- Upper Card: Appeals Queue -->
    <div class="card flex flex-col gap-4 p-4 sm:p-5">
      <div class="flex flex-wrap items-start justify-between gap-3 border-b border-line pb-4">
        <div class="min-w-0">
          <h2 class="text-lg font-bold text-ink">{{ t('admin.appeals.sectionTitle') }}</h2>
          <p class="mt-1 text-sm leading-relaxed text-ink-secondary">{{ t('admin.appeals.sectionDesc') }}</p>
        </div>

        <div
          class="flex flex-wrap items-center gap-1.5"
          role="group"
          :aria-label="t('admin.appeals.filterAria')"
        >
          <button
            type="button"
            class="inline-flex min-h-10 cursor-pointer items-center rounded-control border px-3 text-sm font-semibold whitespace-nowrap transition-colors sm:min-h-9"
            :class="
              appealFilter === 'all'
                ? 'border-primary-border bg-primary-soft text-primary-active'
                : 'border-line-strong bg-surface-subtle text-ink-secondary hover:bg-surface-hover hover:text-ink'
            "
            :aria-pressed="appealFilter === 'all'"
            @click="appealFilter = 'all'"
          >
            {{ t('admin.appeals.filterAll') }}
          </button>
          <button
            type="button"
            class="inline-flex min-h-10 cursor-pointer items-center rounded-control border px-3 text-sm font-semibold whitespace-nowrap transition-colors sm:min-h-9"
            :class="
              appealFilter === PublicAppealStatus.Pending
                ? 'border-primary-border bg-primary-soft text-primary-active'
                : 'border-line-strong bg-surface-subtle text-ink-secondary hover:bg-surface-hover hover:text-ink'
            "
            :aria-pressed="appealFilter === PublicAppealStatus.Pending"
            @click="appealFilter = PublicAppealStatus.Pending"
          >
            {{ t('config.admin.appealStatus.pending') }}
          </button>
          <button
            type="button"
            class="inline-flex min-h-10 cursor-pointer items-center rounded-control border px-3 text-sm font-semibold whitespace-nowrap transition-colors sm:min-h-9"
            :class="
              appealFilter === PublicAppealStatus.Accepted
                ? 'border-primary-border bg-primary-soft text-primary-active'
                : 'border-line-strong bg-surface-subtle text-ink-secondary hover:bg-surface-hover hover:text-ink'
            "
            :aria-pressed="appealFilter === PublicAppealStatus.Accepted"
            @click="appealFilter = PublicAppealStatus.Accepted"
          >
            {{ t('config.admin.appealStatus.accepted') }}
          </button>
          <button
            type="button"
            class="inline-flex min-h-10 cursor-pointer items-center rounded-control border px-3 text-sm font-semibold whitespace-nowrap transition-colors sm:min-h-9"
            :class="
              appealFilter === PublicAppealStatus.Rejected
                ? 'border-primary-border bg-primary-soft text-primary-active'
                : 'border-line-strong bg-surface-subtle text-ink-secondary hover:bg-surface-hover hover:text-ink'
            "
            :aria-pressed="appealFilter === PublicAppealStatus.Rejected"
            @click="appealFilter = PublicAppealStatus.Rejected"
          >
            {{ t('config.admin.appealStatus.rejected') }}
          </button>
          <button
            type="button"
            class="icon-btn"
            :disabled="loadingAppeals"
            :aria-label="t('admin.appeals.refreshAria')"
            @click="loadAppeals"
          >
            <RefreshCw class="size-4" :class="{ 'animate-spin': loadingAppeals }" aria-hidden="true" />
          </button>
        </div>
      </div>

      <div v-if="loadingAppeals && appeals.length === 0" class="py-8 text-center text-sm text-muted">
        {{ t('common.loading') }}
      </div>

      <div
        v-else-if="appeals.length === 0"
        class="rounded-row border border-line bg-surface-subtle py-8 text-center"
      >
        <p class="text-base font-semibold text-ink">{{ t('admin.appeals.emptyTitle') }}</p>
        <p class="mt-1 text-sm text-muted">{{ t('admin.appeals.emptyDesc') }}</p>
      </div>

      <div v-else class="flex flex-col gap-3">
        <article
          v-for="appeal in appeals"
          :key="appeal.id"
          class="flex flex-col gap-3 rounded-row border p-4"
          :class="
            appeal.status === PublicAppealStatus.Pending
              ? 'border-warning-border bg-warning-soft/35'
              : 'border-line bg-surface-subtle'
          "
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <span class="badge" :class="publicAppealStatusTone(appeal.status)">
                {{ publicAppealStatusLabel(appeal.status) }} ({{ appeal.status }})
              </span>
              <span class="badge" :class="publicAppealTypeTone(appeal.appeal_type)">
                {{ publicAppealTypeLabel(appeal.appeal_type) }} ({{ appeal.appeal_type }})
              </span>
              <strong class="font-mono text-base font-bold break-words text-ink">{{ appeal.host }}</strong>
            </div>
            <span class="font-mono text-sm text-muted">{{ formatTime(appeal.created_at) }}</span>
          </div>

          <p class="text-sm leading-relaxed whitespace-pre-wrap text-ink-secondary">{{ appeal.reason }}</p>

          <div class="flex flex-wrap items-center justify-between gap-3 border-t border-line/70 pt-3 text-sm">
            <div class="min-w-0 text-muted">
              <template v-if="appeal.status === PublicAppealStatus.Pending">
                <span>{{ t('admin.appeals.contactLabel', { contact: appeal.contact || '-' }) }}</span>
              </template>
              <template v-else>
                <span>
                  {{
                    t('admin.appeals.handledSummary', {
                      actor: appeal.handled_by || 'admin',
                      time: formatTime(appeal.handled_at),
                      note: appeal.handle_note || '-',
                    })
                  }}
                </span>
              </template>
            </div>

            <div
              v-if="appeal.status === PublicAppealStatus.Pending"
              class="flex flex-wrap items-center gap-2"
            >
              <button
                type="button"
                class="btn btn-sm border-danger-border bg-danger-soft text-danger-ink hover:border-danger"
                @click="openHandleDialog(appeal, 'accept-block')"
              >
                <ShieldAlert class="size-4" aria-hidden="true" />
                <span>{{ t('admin.appeals.actionAcceptBlock') }}</span>
              </button>
              <button
                type="button"
                class="btn btn-sm border-success-border bg-success-soft text-success-ink hover:border-success"
                @click="openHandleDialog(appeal, 'accept')"
              >
                {{ t('admin.appeals.actionAccept') }}
              </button>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                @click="openHandleDialog(appeal, 'reject')"
              >
                {{ t('admin.appeals.actionReject') }}
              </button>
            </div>
          </div>
        </article>
      </div>
    </div>

    <!-- Lower Card: Monthly Reports Management -->
    <div class="card flex flex-col gap-4 p-4 sm:p-5">
      <div class="flex flex-wrap items-start justify-between gap-3 border-b border-line pb-4">
        <div class="min-w-0">
          <h2 class="text-lg font-bold text-ink">{{ t('admin.reports.sectionTitle') }}</h2>
          <p class="mt-1 text-sm leading-relaxed text-ink-secondary">{{ t('admin.reports.sectionDesc') }}</p>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <select
            v-model="selectedMonth"
            class="input rw-select min-h-10 w-auto min-w-[144px] font-mono sm:min-h-9"
            :aria-label="t('admin.reports.monthSelectAria')"
            :disabled="generatingReport"
          >
            <option v-for="m in monthOptions" :key="m" :value="m">{{ m }}</option>
          </select>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="generatingReport"
            @click="handleGenerateReport"
          >
            <FileText class="size-4" aria-hidden="true" />
            <span>{{
              generatingReport ? t('admin.reports.generating') : t('admin.reports.generateBtn')
            }}</span>
          </button>
        </div>
      </div>

      <div v-if="loadingReports && reports.length === 0" class="py-8 text-center text-sm text-muted">
        {{ t('common.loading') }}
      </div>

      <div
        v-else-if="reports.length === 0"
        class="rounded-row border border-line bg-surface-subtle py-8 text-center"
      >
        <p class="text-base font-semibold text-ink">{{ t('admin.reports.emptyTitle') }}</p>
        <p class="mt-1 text-sm text-muted">{{ t('admin.reports.emptyDesc') }}</p>
      </div>

      <div v-else class="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <article
          v-for="report in reports"
          :key="report.id || report.month_key"
          class="flex flex-col gap-3.5 rounded-row border border-line bg-surface-subtle p-4"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <strong class="font-mono text-base font-bold text-ink">
              {{ t('admin.reports.cardTitle', { month: report.month_key }) }}
            </strong>
            <span class="badge" :class="publicReportStatusTone(report.status)">
              {{ publicReportStatusLabel(report.status) }} ({{ report.status }})
            </span>
          </div>

          <div class="grid grid-cols-3 gap-2.5">
            <div class="rounded-control border border-line bg-surface p-2.5">
              <div class="text-sm text-muted">{{ t('admin.reports.kpiSites') }}</div>
              <div class="mt-0.5 font-mono text-lg font-bold text-ink tabular-nums">
                {{ report.observed_site_count }}
              </div>
            </div>
            <div class="rounded-control border border-line bg-surface p-2.5">
              <div class="text-sm text-muted">{{ t('admin.reports.kpiSnapshots') }}</div>
              <div class="mt-0.5 font-mono text-lg font-bold text-ink tabular-nums">
                {{ report.total_snapshot_count }}
              </div>
            </div>
            <div class="rounded-control border border-line bg-surface p-2.5">
              <div class="text-sm text-muted">{{ t('admin.reports.kpiEvents') }}</div>
              <div class="mt-0.5 font-mono text-lg font-bold text-ink tabular-nums">
                {{ report.hike_event_count + report.drop_event_count }}
              </div>
            </div>
          </div>

          <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line/70 pt-3 text-sm">
            <span class="font-mono text-muted">
              <template v-if="report.status === PublicReportStatus.Published && report.published_at">
                {{ t('admin.reports.publishedAt', { time: formatTime(report.published_at) }) }}
              </template>
              <template v-else>
                {{
                  t('admin.reports.updatedAt', { time: formatTime(report.updated_at || report.created_at) })
                }}
              </template>
            </span>

            <div class="flex flex-wrap items-center gap-2">
              <a
                v-if="report.status === PublicReportStatus.Published"
                :href="reportPublicHref(report.month_key)"
                target="_blank"
                rel="noopener noreferrer"
                class="btn btn-secondary btn-sm no-underline"
              >
                <span>{{ t('admin.reports.viewPublicBtn') }}</span>
                <ExternalLink class="size-3.5" aria-hidden="true" />
              </a>

              <button
                v-if="report.status === PublicReportStatus.Published"
                type="button"
                class="btn btn-sm border-danger-border bg-danger-soft text-danger-ink hover:border-danger"
                @click="requestToggleReportStatus(report)"
              >
                {{ t('admin.reports.revertDraftBtn') }}
              </button>
              <button
                v-else
                type="button"
                class="btn btn-primary btn-sm"
                @click="requestToggleReportStatus(report)"
              >
                {{ t('admin.reports.publishBtn') }}
              </button>
            </div>
          </div>
        </article>
      </div>
    </div>

    <!-- Handle Appeal Dialog -->
    <BaseDialog
      :open="!!handlingTarget"
      :title="handleDialogTitle"
      :description="handlingTarget ? t('admin.appeals.dialogDesc', { host: handlingTarget.appeal.host }) : ''"
      width="sm"
      @close="closeHandleDialog"
    >
      <div v-if="handlingTarget" class="flex flex-col gap-3.5">
        <p
          v-if="handlingTarget.mode === 'accept-block'"
          class="rounded-control border border-danger-border bg-danger-soft px-3.5 py-2.5 text-sm text-danger-ink"
        >
          {{ t('admin.appeals.acceptBlockWarning') }}
        </p>

        <div class="rounded-control border border-line bg-surface-subtle p-3 text-sm text-ink-secondary">
          <div class="font-semibold text-ink">
            {{ publicAppealTypeLabel(handlingTarget.appeal.appeal_type) }} ·
            <span class="font-mono">{{ handlingTarget.appeal.host }}</span>
          </div>
          <p class="mt-1 leading-relaxed">{{ handlingTarget.appeal.reason }}</p>
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="admin-appeal-note" class="text-sm font-semibold text-ink">
            {{ t('admin.appeals.handleNoteLabel') }}
          </label>
          <textarea
            id="admin-appeal-note"
            v-model="handleNoteInput"
            rows="3"
            class="input min-h-[88px] py-2"
            :placeholder="t('admin.appeals.handleNotePlaceholder')"
            :disabled="handleSubmitting"
          />
          <p v-if="handleNoteError" class="text-sm font-medium text-danger-ink">{{ handleNoteError }}</p>
        </div>
      </div>

      <template #footer>
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          :disabled="handleSubmitting"
          @click="closeHandleDialog"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          class="btn btn-sm"
          :class="handlingTarget?.mode === 'accept-block' ? 'btn-danger' : 'btn-primary'"
          :disabled="handleSubmitting"
          @click="submitHandleAppeal"
        >
          {{ handleSubmitting ? t('admin.appeals.submitting') : t('common.confirm') }}
        </button>
      </template>
    </BaseDialog>

    <!-- Publish / Revert Monthly Report Confirm Dialog -->
    <ConfirmDialog
      :open="!!togglingReport"
      :title="
        togglingReport?.nextStatus === PublicReportStatus.Published
          ? t('admin.reports.publishDialogTitle')
          : t('admin.reports.revertDialogTitle')
      "
      :description="
        togglingReport
          ? togglingReport.nextStatus === PublicReportStatus.Published
            ? t('admin.reports.publishDialogDesc', { month: togglingReport.report.month_key })
            : t('admin.reports.revertDialogDesc', { month: togglingReport.report.month_key })
          : ''
      "
      :confirm-text="
        togglingReport?.nextStatus === PublicReportStatus.Published
          ? t('admin.reports.publishBtn')
          : t('admin.reports.revertDraftBtn')
      "
      :danger="togglingReport?.nextStatus === PublicReportStatus.Draft"
      :busy="togglingBusy"
      @close="togglingReport = null"
      @confirm="confirmToggleReportStatus"
    />
  </section>
</template>
