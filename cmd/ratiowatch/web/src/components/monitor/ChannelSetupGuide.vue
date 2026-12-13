<script setup lang="ts">
import { Copy, ExternalLink, ZoomIn } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ChannelSetupDiagram from '@/components/monitor/ChannelSetupDiagram.vue'
import BaseDialog from '@/components/ui/BaseDialog.vue'
import { SiteLanguage } from '@/config/locale'
import { ChannelKind } from '@/config/monitor'
import { useToast } from '@/stores/toast'

const props = defineProps<{
  kind: ChannelKind
  open: boolean
  id?: string
}>()

const { t, locale } = useI18n()
const toast = useToast()

const zoomOpen = ref(false)
const sectionRef = ref<HTMLElement | null>(null)

const docHref = computed(() => (locale.value === SiteLanguage.English ? '/en/guide#alerts' : '/guide#alerts'))

const guideTitle = computed(() => {
  if (props.kind === ChannelKind.DingTalk) return t('monitor.channelGuide.dingtalk.title')
  if (props.kind === ChannelKind.Telegram) return t('monitor.channelGuide.telegram.title')
  return t('monitor.channelGuide.wecom.title')
})

const guideCaption = computed(() => {
  if (props.kind === ChannelKind.DingTalk) return t('monitor.channelGuide.dingtalk.caption')
  if (props.kind === ChannelKind.Telegram) return t('monitor.channelGuide.telegram.caption')
  return t('monitor.channelGuide.wecom.caption')
})

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) zoomOpen.value = false
  },
)

async function copyChip(text: string) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    } else {
      // Mount fallback textarea inside the current dialog subtree so top-layer focus/selection stays permitted
      // (回退复制容器挂在当前弹窗子树内，避免原生顶层 dialog 拦截 document.body 焦点)
      const textarea = document.createElement('textarea')
      textarea.value = text
      textarea.setAttribute('readonly', '')
      textarea.className = 'sr-only'
      const host = sectionRef.value ?? document.body
      host.appendChild(textarea)
      textarea.select()
      const copied = document.execCommand('copy')
      host.removeChild(textarea)
      if (!copied) throw new Error('execCommand copy returned false')
    }
    toast.success(t('monitor.channelGuide.copiedToast', { text }))
  } catch {
    toast.error(t('monitor.channelGuide.copyFailedToast', { text }))
  }
}
</script>

<template>
  <section
    v-if="open"
    :id="id"
    ref="sectionRef"
    class="overflow-hidden rounded-row border border-line-strong bg-surface"
    :aria-label="t('monitor.channelGuide.sectionAria')"
  >
    <div
      class="flex flex-wrap items-center justify-between gap-2 border-b border-line bg-surface-subtle px-3.5 py-2.5"
    >
      <div class="flex min-w-0 items-center gap-2 text-sm font-bold text-ink">
        <span class="size-2 shrink-0 rounded-full bg-primary" aria-hidden="true" />
        <span>{{ guideTitle }}</span>
      </div>
      <div class="flex shrink-0 items-center gap-1">
        <button type="button" class="btn-link" @click="zoomOpen = true">
          <ZoomIn class="size-4 shrink-0" aria-hidden="true" />
          <span>{{ t('monitor.channelGuide.zoomBtn') }}</span>
        </button>
        <a :href="docHref" target="_blank" rel="noopener noreferrer" class="btn-link">
          <span>{{ t('monitor.channelGuide.fullDocBtn') }}</span>
          <ExternalLink class="size-4 shrink-0" aria-hidden="true" />
        </a>
      </div>
    </div>

    <div class="flex flex-col gap-3 p-3.5">
      <figure class="m-0">
        <button
          type="button"
          class="block w-full cursor-zoom-in rounded-lg border border-line bg-surface-subtle p-2.5 text-left transition-colors hover:border-primary-border focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
          :title="t('monitor.channelGuide.zoomBtn')"
          :aria-label="t('monitor.channelGuide.zoomFigureAria')"
          @click="zoomOpen = true"
        >
          <ChannelSetupDiagram :kind="kind" />
          <span class="mt-1.5 flex flex-wrap items-center justify-between gap-2 text-sm text-muted">
            <span>{{ guideCaption }}</span>
            <span class="shrink-0 font-medium text-primary-active">
              {{ t('monitor.channelGuide.zoomHint') }}
            </span>
          </span>
        </button>
      </figure>

      <!-- WeCom 3 steps -->
      <template v-if="kind === ChannelKind.Wecom">
        <ol class="m-0 flex list-none flex-col gap-2 p-0">
          <li class="flex items-start gap-2.5 text-sm text-ink-secondary">
            <span
              class="mt-0.5 inline-grid size-6 shrink-0 place-items-center rounded-full border border-primary-border bg-primary-soft text-sm font-bold text-primary-active"
              aria-hidden="true"
            >
              1
            </span>
            <span>
              {{ t('monitor.channelGuide.wecom.step1Lead')
              }}<strong class="font-semibold text-ink">{{
                t('monitor.channelGuide.wecom.step1Highlight')
              }}</strong
              >{{ t('monitor.channelGuide.wecom.step1Tail') }}
            </span>
          </li>
          <li class="flex items-start gap-2.5 text-sm text-ink-secondary">
            <span
              class="mt-0.5 inline-grid size-6 shrink-0 place-items-center rounded-full border border-primary-border bg-primary-soft text-sm font-bold text-primary-active"
              aria-hidden="true"
            >
              2
            </span>
            <span>{{ t('monitor.channelGuide.wecom.step2') }}</span>
          </li>
          <li class="flex items-start gap-2.5 text-sm text-ink-secondary">
            <span
              class="mt-0.5 inline-grid size-6 shrink-0 place-items-center rounded-full border border-primary-border bg-primary-soft text-sm font-bold text-primary-active"
              aria-hidden="true"
            >
              3
            </span>
            <span>
              {{ t('monitor.channelGuide.wecom.step3Lead')
              }}<strong class="font-semibold text-ink">{{
                t('monitor.channelGuide.wecom.step3Highlight')
              }}</strong
              >{{ t('monitor.channelGuide.wecom.step3Mid')
              }}<code class="rounded bg-surface-subtle px-1.5 py-0.5 font-mono text-sm break-all text-ink"
                >qyapi.weixin.qq.com/…</code
              >{{ t('monitor.channelGuide.wecom.step3Tail') }}
            </span>
          </li>
        </ol>
        <div
          class="rounded-lg border border-warning-border bg-warning-soft px-3 py-2 text-sm text-warning-ink"
        >
          {{ t('monitor.channelGuide.wecom.note') }}
        </div>
      </template>

      <!-- DingTalk 3 steps -->
      <template v-else-if="kind === ChannelKind.DingTalk">
        <ol class="m-0 flex list-none flex-col gap-2 p-0">
          <li class="flex items-start gap-2.5 text-sm text-ink-secondary">
            <span
              class="mt-0.5 inline-grid size-6 shrink-0 place-items-center rounded-full border border-primary-border bg-primary-soft text-sm font-bold text-primary-active"
              aria-hidden="true"
            >
              1
            </span>
            <span>
              {{ t('monitor.channelGuide.dingtalk.step1Lead')
              }}<strong class="font-semibold text-ink">{{
                t('monitor.channelGuide.dingtalk.step1Highlight')
              }}</strong
              >{{ t('monitor.channelGuide.dingtalk.step1Tail') }}
            </span>
          </li>
          <li class="flex items-start gap-2.5 text-sm text-ink-secondary">
            <span
              class="mt-0.5 inline-grid size-6 shrink-0 place-items-center rounded-full border border-primary-border bg-primary-soft text-sm font-bold text-primary-active"
              aria-hidden="true"
            >
              2
            </span>
            <span>
              {{ t('monitor.channelGuide.dingtalk.step2Lead')
              }}<strong class="font-semibold text-ink">{{
                t('monitor.channelGuide.dingtalk.step2Highlight')
              }}</strong
              >{{ t('monitor.channelGuide.dingtalk.step2Mid')
              }}<code class="rounded bg-surface-subtle px-1.5 py-0.5 font-mono text-sm text-ink">SEC…</code
              >{{ t('monitor.channelGuide.dingtalk.step2Tail') }}
            </span>
          </li>
          <li class="flex items-start gap-2.5 text-sm text-ink-secondary">
            <span
              class="mt-0.5 inline-grid size-6 shrink-0 place-items-center rounded-full border border-primary-border bg-primary-soft text-sm font-bold text-primary-active"
              aria-hidden="true"
            >
              3
            </span>
            <span>
              {{ t('monitor.channelGuide.dingtalk.step3Lead')
              }}<strong class="font-semibold text-ink">{{
                t('monitor.channelGuide.dingtalk.step3Highlight')
              }}</strong
              >{{ t('monitor.channelGuide.dingtalk.step3Mid')
              }}<code class="rounded bg-surface-subtle px-1.5 py-0.5 font-mono text-sm break-all text-ink"
                >oapi.dingtalk.com/robot/send?access_token=…</code
              >{{ t('monitor.channelGuide.dingtalk.step3Tail') }}
            </span>
          </li>
        </ol>
        <div
          class="rounded-lg border border-warning-border bg-warning-soft px-3 py-2 text-sm text-warning-ink"
        >
          {{ t('monitor.channelGuide.dingtalk.note') }}
        </div>
      </template>

      <!-- Telegram 3 steps -->
      <template v-else>
        <ol class="m-0 flex list-none flex-col gap-2 p-0">
          <li class="flex items-start gap-2.5 text-sm text-ink-secondary">
            <span
              class="mt-0.5 inline-grid size-6 shrink-0 place-items-center rounded-full border border-primary-border bg-primary-soft text-sm font-bold text-primary-active"
              aria-hidden="true"
            >
              1
            </span>
            <span>
              {{ t('monitor.channelGuide.telegram.step1Lead')
              }}<button
                type="button"
                class="mx-0.5 inline-flex cursor-pointer items-center gap-1 rounded-md border border-line-strong bg-surface-subtle px-1.5 py-0.5 align-baseline font-mono text-sm font-semibold text-primary-active transition-colors hover:border-primary hover:bg-primary-soft focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
                :title="t('monitor.channelGuide.copyChipTitle', { text: '@BotFather' })"
                @click="copyChip('@BotFather')"
              >
                <span>@BotFather</span>
                <Copy class="size-3.5 shrink-0" aria-hidden="true" /></button
              >{{ t('monitor.channelGuide.telegram.step1Mid1')
              }}<button
                type="button"
                class="mx-0.5 inline-flex cursor-pointer items-center gap-1 rounded-md border border-line-strong bg-surface-subtle px-1.5 py-0.5 align-baseline font-mono text-sm font-semibold text-primary-active transition-colors hover:border-primary hover:bg-primary-soft focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
                :title="t('monitor.channelGuide.copyChipTitle', { text: '/newbot' })"
                @click="copyChip('/newbot')"
              >
                <span>/newbot</span>
                <Copy class="size-3.5 shrink-0" aria-hidden="true" /></button
              >{{ t('monitor.channelGuide.telegram.step1Mid2')
              }}<code class="rounded bg-surface-subtle px-1.5 py-0.5 font-mono text-sm text-ink">bot</code
              >{{ t('monitor.channelGuide.telegram.step1Mid3')
              }}<strong class="font-semibold text-ink">{{
                t('monitor.channelGuide.telegram.step1Highlight')
              }}</strong
              >{{ t('monitor.channelGuide.telegram.step1Tail') }}
            </span>
          </li>
          <li class="flex items-start gap-2.5 text-sm text-ink-secondary">
            <span
              class="mt-0.5 inline-grid size-6 shrink-0 place-items-center rounded-full border border-primary-border bg-primary-soft text-sm font-bold text-primary-active"
              aria-hidden="true"
            >
              2
            </span>
            <span>
              {{ t('monitor.channelGuide.telegram.step2Lead')
              }}<strong class="font-semibold text-ink">{{
                t('monitor.channelGuide.telegram.step2Highlight')
              }}</strong
              >{{ t('monitor.channelGuide.telegram.step2Tail') }}
            </span>
          </li>
          <li class="flex items-start gap-2.5 text-sm text-ink-secondary">
            <span
              class="mt-0.5 inline-grid size-6 shrink-0 place-items-center rounded-full border border-primary-border bg-primary-soft text-sm font-bold text-primary-active"
              aria-hidden="true"
            >
              3
            </span>
            <span>
              {{ t('monitor.channelGuide.telegram.step3Lead')
              }}<button
                type="button"
                class="mx-0.5 inline-flex cursor-pointer items-center gap-1 rounded-md border border-line-strong bg-surface-subtle px-1.5 py-0.5 align-baseline font-mono text-sm font-semibold text-primary-active transition-colors hover:border-primary hover:bg-primary-soft focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
                :title="t('monitor.channelGuide.copyChipTitle', { text: '@userinfobot' })"
                @click="copyChip('@userinfobot')"
              >
                <span>@userinfobot</span>
                <Copy class="size-3.5 shrink-0" aria-hidden="true" /></button
              >{{ t('monitor.channelGuide.telegram.step3Mid1')
              }}<strong class="font-semibold text-ink">{{
                t('monitor.channelGuide.telegram.step3Highlight')
              }}</strong
              >{{ t('monitor.channelGuide.telegram.step3Mid2')
              }}<code class="rounded bg-surface-subtle px-1.5 py-0.5 font-mono text-sm text-ink"
                >-1001234567890</code
              >{{ t('monitor.channelGuide.telegram.step3Tail') }}
            </span>
          </li>
        </ol>
        <div
          class="rounded-lg border border-primary-border bg-primary-tint px-3 py-2 text-sm text-primary-active"
        >
          {{ t('monitor.channelGuide.telegram.note') }}
        </div>
      </template>
    </div>
  </section>

  <BaseDialog
    :open="zoomOpen"
    :title="guideTitle"
    :description="guideCaption"
    width="lg"
    close-on-mask
    @close="zoomOpen = false"
  >
    <div class="rounded-row border border-line bg-surface-subtle p-3">
      <ChannelSetupDiagram :kind="kind" />
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary btn-sm" @click="zoomOpen = false">
        {{ t('common.close') }}
      </button>
    </template>
  </BaseDialog>
</template>
