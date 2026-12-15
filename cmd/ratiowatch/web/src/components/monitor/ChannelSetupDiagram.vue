<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChannelKind } from '@/config/monitor'

defineProps<{
  kind: ChannelKind
}>()

const { t } = useI18n()
// Unique marker id per mounted SVG instance so inline preview and zoomed dialog never collide
// (每个 SVG 实例使用唯一箭头标记 ID，避免行内缩略图与放大弹窗同时渲染时发生 ID 冲突)
const arrowMarkerId = `rw-guide-arr-${useId()}`
</script>

<template>
  <svg
    v-if="kind === ChannelKind.Wecom"
    viewBox="0 0 660 168"
    xmlns="http://www.w3.org/2000/svg"
    class="block h-auto w-full"
    role="img"
    :aria-label="t('monitor.channelGuide.wecom.diagramAria')"
  >
    <defs>
      <marker
        :id="arrowMarkerId"
        viewBox="0 0 10 10"
        refX="8"
        refY="5"
        markerWidth="6"
        markerHeight="6"
        orient="auto"
      >
        <path d="M 0 1 L 8 5 L 0 9 z" fill="var(--pri)" />
      </marker>
    </defs>

    <!-- Step 1 -->
    <rect x="4" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="4" y="6" width="196" height="30" rx="10" fill="var(--surface-band)" />
    <text x="16" y="26" font-size="13" font-weight="700" fill="var(--fg)">
      {{ t('monitor.channelGuide.wecom.diagramStep1Title') }}
    </text>
    <rect
      x="168"
      y="12"
      width="24"
      height="18"
      rx="4"
      fill="var(--bad-soft)"
      stroke="var(--bad)"
      stroke-width="1.5"
    />
    <text x="180" y="25" font-size="12" font-weight="700" text-anchor="middle" fill="var(--bad-ink)">
      ···
    </text>
    <rect x="16" y="48" width="172" height="30" rx="6" fill="var(--surface-subtle)" stroke="var(--line)" />
    <text x="26" y="68" font-size="12" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.wecom.diagramStep1Row1') }}
    </text>
    <rect
      x="16"
      y="86"
      width="172"
      height="34"
      rx="6"
      fill="var(--ok-soft)"
      stroke="var(--ok)"
      stroke-width="1.6"
    />
    <text x="26" y="108" font-size="13" font-weight="700" fill="var(--ok-ink)">
      {{ t('monitor.channelGuide.wecom.diagramStep1Action') }}
    </text>
    <text x="16" y="144" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.wecom.diagramStep1Hint') }}
    </text>

    <line
      x1="204"
      y1="84"
      x2="224"
      y2="84"
      stroke="var(--pri)"
      stroke-width="2"
      :marker-end="`url(#${arrowMarkerId})`"
    />

    <!-- Step 2 -->
    <rect x="232" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="232" y="6" width="196" height="30" rx="10" fill="var(--surface-band)" />
    <text x="244" y="26" font-size="13" font-weight="700" fill="var(--fg)">
      {{ t('monitor.channelGuide.wecom.diagramStep2Title') }}
    </text>
    <rect
      x="244"
      y="48"
      width="172"
      height="32"
      rx="6"
      fill="var(--pri-soft)"
      stroke="var(--pri)"
      stroke-width="1.5"
    />
    <text x="330" y="69" font-size="13" font-weight="700" text-anchor="middle" fill="var(--pri-active)">
      {{ t('monitor.channelGuide.wecom.diagramStep2Action') }}
    </text>
    <rect x="244" y="90" width="172" height="28" rx="6" fill="var(--surface-subtle)" stroke="var(--line)" />
    <text x="254" y="108" font-size="12" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.wecom.diagramStep2Name') }}
    </text>
    <rect x="336" y="126" width="80" height="24" rx="6" fill="var(--pri)" />
    <text x="376" y="142" font-size="12" font-weight="700" text-anchor="middle" fill="var(--pri-fg)">
      {{ t('monitor.channelGuide.wecom.diagramStep2Btn') }}
    </text>

    <line
      x1="432"
      y1="84"
      x2="452"
      y2="84"
      stroke="var(--pri)"
      stroke-width="2"
      :marker-end="`url(#${arrowMarkerId})`"
    />

    <!-- Step 3 -->
    <rect x="460" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="460" y="6" width="196" height="30" rx="10" fill="var(--surface-band)" />
    <text x="472" y="26" font-size="13" font-weight="700" fill="var(--fg)">
      {{ t('monitor.channelGuide.wecom.diagramStep3Title') }}
    </text>
    <text x="472" y="54" font-size="12" font-weight="600" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.wecom.diagramStep3Label') }}
    </text>
    <rect
      x="472"
      y="62"
      width="172"
      height="44"
      rx="6"
      fill="var(--bad-soft)"
      stroke="var(--bad)"
      stroke-width="1.8"
    />
    <text x="480" y="80" font-size="11" font-family="var(--font-mono)" fill="var(--bad-ink)">
      https://qyapi.weixin.
    </text>
    <text x="480" y="96" font-size="11" font-family="var(--font-mono)" fill="var(--bad-ink)">
      qq.com/...?key=xxxx
    </text>
    <rect x="472" y="116" width="172" height="30" rx="6" fill="var(--ok-soft)" stroke="var(--ok-border)" />
    <text x="558" y="135" font-size="12" font-weight="700" text-anchor="middle" fill="var(--ok-ink)">
      {{ t('monitor.channelGuide.wecom.diagramStep3Cta') }}
    </text>
  </svg>

  <svg
    v-else-if="kind === ChannelKind.DingTalk"
    viewBox="0 0 660 168"
    xmlns="http://www.w3.org/2000/svg"
    class="block h-auto w-full"
    role="img"
    :aria-label="t('monitor.channelGuide.dingtalk.diagramAria')"
  >
    <defs>
      <marker
        :id="arrowMarkerId"
        viewBox="0 0 10 10"
        refX="8"
        refY="5"
        markerWidth="6"
        markerHeight="6"
        orient="auto"
      >
        <path d="M 0 1 L 8 5 L 0 9 z" fill="var(--pri)" />
      </marker>
    </defs>

    <!-- Step 1 -->
    <rect x="4" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="4" y="6" width="196" height="30" rx="10" fill="var(--surface-band)" />
    <text x="16" y="26" font-size="13" font-weight="700" fill="var(--fg)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep1Title') }}
    </text>
    <rect x="16" y="48" width="172" height="28" rx="6" fill="var(--surface-subtle)" stroke="var(--line)" />
    <text x="26" y="66" font-size="12" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep1Row1') }}
    </text>
    <rect
      x="16"
      y="86"
      width="172"
      height="38"
      rx="6"
      fill="var(--pri-soft)"
      stroke="var(--pri)"
      stroke-width="1.6"
    />
    <text x="26" y="109" font-size="13" font-weight="700" fill="var(--pri-active)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep1Action') }}
    </text>
    <text x="16" y="144" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep1Hint') }}
    </text>

    <line
      x1="204"
      y1="84"
      x2="224"
      y2="84"
      stroke="var(--pri)"
      stroke-width="2"
      :marker-end="`url(#${arrowMarkerId})`"
    />

    <!-- Step 2 -->
    <rect x="232" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="232" y="6" width="196" height="30" rx="10" fill="var(--surface-band)" />
    <text x="244" y="26" font-size="13" font-weight="700" fill="var(--fg)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep2Title') }}
    </text>
    <text x="244" y="54" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep2Opt1') }}
    </text>
    <rect
      x="244"
      y="62"
      width="172"
      height="58"
      rx="6"
      fill="var(--bad-soft)"
      stroke="var(--bad)"
      stroke-width="1.8"
    />
    <text x="254" y="81" font-size="13" font-weight="700" fill="var(--bad-ink)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep2Opt2') }}
    </text>
    <text x="254" y="104" font-size="11" font-family="var(--font-mono)" fill="var(--bad-ink)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep2Secret') }}
    </text>
    <text x="244" y="144" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep2Hint') }}
    </text>

    <line
      x1="432"
      y1="84"
      x2="452"
      y2="84"
      stroke="var(--pri)"
      stroke-width="2"
      :marker-end="`url(#${arrowMarkerId})`"
    />

    <!-- Step 3 -->
    <rect x="460" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="460" y="6" width="196" height="30" rx="10" fill="var(--surface-band)" />
    <text x="472" y="26" font-size="13" font-weight="700" fill="var(--fg)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep3Title') }}
    </text>
    <text x="472" y="54" font-size="12" font-weight="600" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep3Label') }}
    </text>
    <rect
      x="472"
      y="62"
      width="172"
      height="44"
      rx="6"
      fill="var(--ok-soft)"
      stroke="var(--ok)"
      stroke-width="1.8"
    />
    <text x="480" y="80" font-size="11" font-family="var(--font-mono)" fill="var(--ok-ink)">
      https://oapi.dingtalk.
    </text>
    <text x="480" y="96" font-size="11" font-family="var(--font-mono)" fill="var(--ok-ink)">
      com/robot/send?access...
    </text>
    <text x="472" y="132" font-size="12" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep3Note1') }}
    </text>
    <text x="472" y="148" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.dingtalk.diagramStep3Note2') }}
    </text>
  </svg>

  <svg
    v-else-if="kind === ChannelKind.Feishu"
    viewBox="0 0 660 168"
    xmlns="http://www.w3.org/2000/svg"
    class="block h-auto w-full"
    role="img"
    :aria-label="t('monitor.channelGuide.feishu.diagramAria')"
  >
    <defs>
      <marker
        :id="arrowMarkerId"
        viewBox="0 0 10 10"
        refX="8"
        refY="5"
        markerWidth="6"
        markerHeight="6"
        orient="auto"
      >
        <path d="M 0 1 L 8 5 L 0 9 z" fill="var(--pri)" />
      </marker>
    </defs>

    <!-- Step 1 -->
    <rect x="4" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="4" y="6" width="196" height="30" rx="10" fill="var(--tg-soft)" />
    <text x="16" y="26" font-size="13" font-weight="700" fill="var(--tg-ink)">
      {{ t('monitor.channelGuide.feishu.diagramStep1Title') }}
    </text>
    <rect x="16" y="48" width="172" height="28" rx="6" fill="var(--surface-subtle)" stroke="var(--line)" />
    <text x="26" y="66" font-size="12" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.feishu.diagramStep1Row1') }}
    </text>
    <rect
      x="16"
      y="86"
      width="172"
      height="36"
      rx="6"
      fill="var(--pri-soft)"
      stroke="var(--pri)"
      stroke-width="1.6"
    />
    <text x="26" y="109" font-size="13" font-weight="700" fill="var(--pri-active)">
      {{ t('monitor.channelGuide.feishu.diagramStep1Action') }}
    </text>
    <text x="16" y="144" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.feishu.diagramStep1Hint') }}
    </text>

    <line
      x1="204"
      y1="84"
      x2="224"
      y2="84"
      stroke="var(--pri)"
      stroke-width="2"
      :marker-end="`url(#${arrowMarkerId})`"
    />

    <!-- Step 2 -->
    <rect x="232" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="232" y="6" width="196" height="30" rx="10" fill="var(--tg-soft)" />
    <text x="244" y="26" font-size="13" font-weight="700" fill="var(--tg-ink)">
      {{ t('monitor.channelGuide.feishu.diagramStep2Title') }}
    </text>
    <text x="244" y="54" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.feishu.diagramStep2Opt1') }}
    </text>
    <rect
      x="244"
      y="62"
      width="172"
      height="58"
      rx="6"
      fill="var(--bad-soft)"
      stroke="var(--bad)"
      stroke-width="1.8"
    />
    <text x="254" y="81" font-size="13" font-weight="700" fill="var(--bad-ink)">
      {{ t('monitor.channelGuide.feishu.diagramStep2Opt2') }}
    </text>
    <text x="254" y="104" font-size="11" font-family="var(--font-mono)" fill="var(--bad-ink)">
      {{ t('monitor.channelGuide.feishu.diagramStep2Secret') }}
    </text>
    <text x="244" y="144" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.feishu.diagramStep2Hint') }}
    </text>

    <line
      x1="432"
      y1="84"
      x2="452"
      y2="84"
      stroke="var(--pri)"
      stroke-width="2"
      :marker-end="`url(#${arrowMarkerId})`"
    />

    <!-- Step 3 -->
    <rect x="460" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="460" y="6" width="196" height="30" rx="10" fill="var(--tg-soft)" />
    <text x="472" y="26" font-size="13" font-weight="700" fill="var(--tg-ink)">
      {{ t('monitor.channelGuide.feishu.diagramStep3Title') }}
    </text>
    <text x="472" y="54" font-size="12" font-weight="600" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.feishu.diagramStep3Label') }}
    </text>
    <rect
      x="472"
      y="62"
      width="172"
      height="44"
      rx="6"
      fill="var(--ok-soft)"
      stroke="var(--ok)"
      stroke-width="1.8"
    />
    <text x="480" y="80" font-size="11" font-family="var(--font-mono)" fill="var(--ok-ink)">
      https://open.feishu.cn/
    </text>
    <text x="480" y="96" font-size="11" font-family="var(--font-mono)" fill="var(--ok-ink)">
      open-apis/bot/v2/hook/...
    </text>
    <text x="472" y="132" font-size="12" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.feishu.diagramStep3Note1') }}
    </text>
    <text x="472" y="148" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.feishu.diagramStep3Note2') }}
    </text>
  </svg>

  <svg
    v-else-if="kind === ChannelKind.Webhook"
    viewBox="0 0 660 168"
    xmlns="http://www.w3.org/2000/svg"
    class="block h-auto w-full"
    role="img"
    :aria-label="t('monitor.channelGuide.webhook.diagramAria')"
  >
    <defs>
      <marker
        :id="arrowMarkerId"
        viewBox="0 0 10 10"
        refX="8"
        refY="5"
        markerWidth="6"
        markerHeight="6"
        orient="auto"
      >
        <path d="M 0 1 L 8 5 L 0 9 z" fill="var(--pri)" />
      </marker>
    </defs>

    <!-- Step 1 -->
    <rect x="4" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="4" y="6" width="196" height="30" rx="10" fill="var(--warn-soft)" />
    <text x="16" y="26" font-size="13" font-weight="700" fill="var(--warn-ink)">
      {{ t('monitor.channelGuide.webhook.diagramStep1Title') }}
    </text>
    <rect
      x="16"
      y="48"
      width="172"
      height="44"
      rx="6"
      fill="var(--pri-soft)"
      stroke="var(--pri)"
      stroke-width="1.5"
    />
    <text
      x="24"
      y="66"
      font-size="11"
      font-family="var(--font-mono)"
      font-weight="700"
      fill="var(--pri-active)"
    >
      POST https://hooks.
    </text>
    <text x="24" y="82" font-size="11" font-family="var(--font-mono)" fill="var(--pri-active)">
      example.com/alerts
    </text>
    <text x="16" y="114" font-size="12" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.webhook.diagramStep1Row1') }}
    </text>
    <text x="16" y="144" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.webhook.diagramStep1Hint') }}
    </text>

    <line
      x1="204"
      y1="84"
      x2="224"
      y2="84"
      stroke="var(--pri)"
      stroke-width="2"
      :marker-end="`url(#${arrowMarkerId})`"
    />

    <!-- Step 2 -->
    <rect x="232" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="232" y="6" width="196" height="30" rx="10" fill="var(--warn-soft)" />
    <text x="244" y="26" font-size="13" font-weight="700" fill="var(--warn-ink)">
      {{ t('monitor.channelGuide.webhook.diagramStep2Title') }}
    </text>
    <rect
      x="244"
      y="46"
      width="172"
      height="74"
      rx="6"
      fill="var(--surface-subtle)"
      stroke="var(--line-strong)"
    />
    <text x="252" y="64" font-size="11" font-family="var(--font-mono)" fill="var(--fg)">
      X-RatioWatch-Event
    </text>
    <text x="252" y="80" font-size="11" font-family="var(--font-mono)" fill="var(--fg)">
      X-RatioWatch-Timestamp
    </text>
    <text x="252" y="96" font-size="11" font-family="var(--font-mono)" fill="var(--fg)">
      X-RatioWatch-Delivery
    </text>
    <text
      x="252"
      y="112"
      font-size="11"
      font-family="var(--font-mono)"
      font-weight="700"
      fill="var(--bad-ink)"
    >
      X-RatioWatch-Signature
    </text>
    <text x="244" y="144" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.webhook.diagramStep2Hint') }}
    </text>

    <line
      x1="432"
      y1="84"
      x2="452"
      y2="84"
      stroke="var(--pri)"
      stroke-width="2"
      :marker-end="`url(#${arrowMarkerId})`"
    />

    <!-- Step 3 -->
    <rect x="460" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="460" y="6" width="196" height="30" rx="10" fill="var(--warn-soft)" />
    <text x="472" y="26" font-size="13" font-weight="700" fill="var(--warn-ink)">
      {{ t('monitor.channelGuide.webhook.diagramStep3Title') }}
    </text>
    <rect
      x="472"
      y="46"
      width="172"
      height="62"
      rx="6"
      fill="var(--ok-soft)"
      stroke="var(--ok)"
      stroke-width="1.6"
    />
    <text x="480" y="65" font-size="11" font-family="var(--font-mono)" font-weight="700" fill="var(--ok-ink)">
      sha256=HMAC-SHA256(
    </text>
    <text x="480" y="81" font-size="11" font-family="var(--font-mono)" fill="var(--ok-ink)">
      secret, ts + "." + body
    </text>
    <text x="480" y="97" font-size="11" font-family="var(--font-mono)" font-weight="700" fill="var(--ok-ink)">
      ) → HTTP 2xx OK
    </text>
    <text x="472" y="132" font-size="12" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.webhook.diagramStep3Note1') }}
    </text>
    <text x="472" y="148" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.webhook.diagramStep3Note2') }}
    </text>
  </svg>

  <svg
    v-else
    viewBox="0 0 660 168"
    xmlns="http://www.w3.org/2000/svg"
    class="block h-auto w-full"
    role="img"
    :aria-label="t('monitor.channelGuide.telegram.diagramAria')"
  >
    <defs>
      <marker
        :id="arrowMarkerId"
        viewBox="0 0 10 10"
        refX="8"
        refY="5"
        markerWidth="6"
        markerHeight="6"
        orient="auto"
      >
        <path d="M 0 1 L 8 5 L 0 9 z" fill="var(--pri)" />
      </marker>
    </defs>

    <!-- Step 1 -->
    <rect x="4" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="4" y="6" width="196" height="30" rx="10" fill="var(--tg-soft)" />
    <text x="16" y="26" font-size="13" font-weight="700" fill="var(--tg-ink)">
      {{ t('monitor.channelGuide.telegram.diagramStep1Title') }}
    </text>
    <rect x="92" y="44" width="96" height="24" rx="8" fill="var(--pri)" />
    <text
      x="140"
      y="60"
      font-size="12"
      font-family="var(--font-mono)"
      font-weight="700"
      text-anchor="middle"
      fill="var(--pri-fg)"
    >
      /newbot
    </text>
    <rect
      x="16"
      y="76"
      width="172"
      height="48"
      rx="8"
      fill="var(--bad-soft)"
      stroke="var(--bad)"
      stroke-width="1.6"
    />
    <text x="24" y="95" font-size="12" font-weight="700" fill="var(--bad-ink)">Use this token:</text>
    <text x="24" y="113" font-size="11" font-family="var(--font-mono)" fill="var(--bad-ink)">
      123456789:AAH...
    </text>
    <text x="16" y="146" font-size="12" fill="var(--mute)">
      {{ t('monitor.channelGuide.telegram.diagramStep1Hint') }}
    </text>

    <line
      x1="204"
      y1="84"
      x2="224"
      y2="84"
      stroke="var(--pri)"
      stroke-width="2"
      :marker-end="`url(#${arrowMarkerId})`"
    />

    <!-- Step 2 -->
    <rect x="232" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="232" y="6" width="196" height="30" rx="10" fill="var(--tg-soft)" />
    <text x="244" y="26" font-size="13" font-weight="700" fill="var(--tg-ink)">
      {{ t('monitor.channelGuide.telegram.diagramStep2Title') }}
    </text>
    <rect x="244" y="48" width="172" height="32" rx="8" fill="var(--surface-subtle)" stroke="var(--line)" />
    <text x="254" y="68" font-size="12" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.telegram.diagramStep2Link') }}
    </text>
    <rect
      x="274"
      y="90"
      width="112"
      height="32"
      rx="8"
      fill="var(--ok-soft)"
      stroke="var(--ok)"
      stroke-width="1.8"
    />
    <text x="330" y="111" font-size="13" font-weight="700" text-anchor="middle" fill="var(--ok-ink)">
      {{ t('monitor.channelGuide.telegram.diagramStep2Btn') }}
    </text>
    <text x="244" y="146" font-size="12" fill="var(--warn-ink)">
      {{ t('monitor.channelGuide.telegram.diagramStep2Hint') }}
    </text>

    <line
      x1="432"
      y1="84"
      x2="452"
      y2="84"
      stroke="var(--pri)"
      stroke-width="2"
      :marker-end="`url(#${arrowMarkerId})`"
    />

    <!-- Step 3 -->
    <rect x="460" y="6" width="196" height="156" rx="10" fill="var(--bar)" stroke="var(--line-strong)" />
    <rect x="460" y="6" width="196" height="30" rx="10" fill="var(--tg-soft)" />
    <text x="472" y="26" font-size="13" font-weight="700" fill="var(--tg-ink)">
      {{ t('monitor.channelGuide.telegram.diagramStep3Title') }}
    </text>
    <rect
      x="472"
      y="46"
      width="172"
      height="44"
      rx="8"
      fill="var(--ok-soft)"
      stroke="var(--ok)"
      stroke-width="1.6"
    />
    <text x="480" y="64" font-size="12" font-weight="700" fill="var(--ok-ink)">
      {{ t('monitor.channelGuide.telegram.diagramStep3Dm') }}
    </text>
    <text x="480" y="81" font-size="12" font-family="var(--font-mono)" fill="var(--ok-ink)">
      Id: 682910432
    </text>
    <rect x="472" y="98" width="172" height="48" rx="8" fill="var(--surface-subtle)" stroke="var(--line)" />
    <text x="480" y="117" font-size="12" font-weight="600" fill="var(--fg-secondary)">
      {{ t('monitor.channelGuide.telegram.diagramStep3Group') }}
    </text>
    <text x="480" y="135" font-size="11" font-family="var(--font-mono)" fill="var(--mute)">
      {{ t('monitor.channelGuide.telegram.diagramStep3GroupId') }}
    </text>
  </svg>
</template>
