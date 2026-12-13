<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { SiteLanguage } from '@/config/locale'
import { currentLanguage } from '@/i18n'

const { t } = useI18n()
const homeHref = computed(() => (currentLanguage() === SiteLanguage.Chinese ? '/' : '/en'))
</script>

<template>
  <div class="flex min-h-dvh flex-col items-center justify-center gap-3 bg-canvas p-4 text-center">
    <p class="font-mono text-3xl font-semibold text-muted">404</p>
    <h1 class="text-2xl font-semibold text-ink">{{ t('notFound.title') }}</h1>
    <p class="text-base text-muted">{{ t('notFound.desc') }}</p>
    <a :href="homeHref" class="btn btn-primary">{{ t('notFound.back') }}</a>
  </div>
</template>
