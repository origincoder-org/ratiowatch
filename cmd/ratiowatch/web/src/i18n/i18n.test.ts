import { describe, expect, it } from 'vitest'
import { createI18n } from 'vue-i18n'
import en from './en'
import zh from './zh'

type LeafEntry = { key: string; raw: string }

const leaves = (o: object, prefix = ''): LeafEntry[] =>
  Object.entries(o).flatMap(([k, v]) =>
    typeof v === 'object' && v !== null
      ? leaves(v, `${prefix}${k}.`)
      : [{ key: `${prefix}${k}`, raw: String(v) }],
  )

const keys = (o: object): string[] => leaves(o).map((entry) => entry.key)

const sampleParams: Record<string, string | number> = {
  account: 'ops@example.com',
  actor: 'admin',
  alerts: 2,
  alertsPart: '2 alerts sent',
  changed: 3,
  column: 'Change',
  contact: 'ops@relay.example',
  count: 4,
  created: 3,
  date: '2026-12-12',
  days: 30,
  device: 'Chrome · macOS',
  dir: 'descending',
  down: 1,
  enabled: 2,
  end: '2026-12-11',
  error: 'timeout',
  failed: 1,
  field: 'Polling Interval',
  from: 'old-group',
  group: 'vip',
  groups: 'vip, default',
  hike: '+25%',
  host: 'relay.example.com',
  ip: '203.0.113.10',
  key: 'site.public_url',
  kind: 'WeCom',
  limit: '1.20×',
  max: 86400,
  min: 60,
  missing: 1,
  month: '2026-12',
  ms: 142,
  n: 2,
  name: 'claude-pro',
  note: 'verified via DNS TXT',
  page: 1,
  path: '/api/pricing',
  protocol: 'Sub2API',
  query: 'claude',
  ratio: '1.20×',
  reason: 'owner requested takedown',
  remark: 'Primary relay',
  remove: 0,
  rename: 1,
  selected: 3,
  sites: 2,
  size: 20,
  start: '2026-11-12',
  status: 'Sent',
  text: '@BotFather',
  time: '14:25',
  title: 'Ops Bot',
  to: 'new-group',
  today: '12-11',
  total: 3,
  totalPages: 2,
  up: 2,
  updated: 1,
  yesterday: '12-10',
}

// Keys intentionally left blank when an enum falls back to unknown (有意留空的兜底枚举词条)
const intentionallyEmptyKeys = new Set(['config.monitor.protocolBindHint.unknown'])

describe('i18n', () => {
  it('zh and en have the same keys', () => {
    expect(keys(en).sort()).toEqual(keys(zh).sort())
  })

  it('compiles and renders every zh and en leaf key via real createI18n without SyntaxError', () => {
    const i18n = createI18n({
      legacy: false,
      locale: 'zh',
      fallbackLocale: 'zh',
      messages: { zh, en },
    })

    for (const [locale, bundle] of [
      ['zh', zh],
      ['en', en],
    ] as const) {
      i18n.global.locale.value = locale

      for (const { key, raw } of leaves(bundle)) {
        let rendered = ''
        expect(
          () => {
            rendered = i18n.global.t(key, sampleParams)
          },
          `vue-i18n failed to compile ${locale}.${key} (${JSON.stringify(raw)})`,
        ).not.toThrow()

        if (intentionallyEmptyKeys.has(key)) {
          expect(rendered).toBe('')
        } else {
          expect(rendered.trim().length, `${locale}.${key} rendered empty`).toBeGreaterThan(0)
          expect(rendered, `${locale}.${key} fell back to key`).not.toBe(key)
        }
      }

      // Escaped literal '@' in email placeholders must render as a valid email example
      expect(i18n.global.t('login.emailPlaceholder')).toBe('name@example.com')
      expect(i18n.global.t('register.emailPlaceholder')).toBe('name@example.com')
    }
  })

  it('renders proper English singular and plural forms for count-based keys', () => {
    const i18n = createI18n({
      legacy: false,
      locale: 'en',
      fallbackLocale: 'zh',
      messages: { zh, en },
    })
    const t = i18n.global.t

    expect(t('admin.sites.changesCount', { count: 1 }, 1)).toBe('1 change')
    expect(t('admin.sites.changesCount', { count: 3 }, 3)).toBe('3 changes')
    expect(t('admin.sites.changesWithHike', { count: 1, hike: '+10%' }, 1)).toBe('1 change (max +10%)')
    expect(t('admin.sites.changesWithHike', { count: 2, hike: '+10%' }, 2)).toBe('2 changes (max +10%)')
    expect(t('admin.sites.groupCount', { count: 0 }, 0)).toBe('0 groups')
    expect(t('admin.sites.groupCount', { count: 1 }, 1)).toBe('1 group')
    expect(t('admin.sites.groupCount', { count: 4 }, 4)).toBe('4 groups')
    expect(t('admin.sites.observedDays', { days: 1 }, 1)).toBe('1 day')
    expect(t('admin.sites.observedDays', { days: 5 }, 5)).toBe('5 days')
    expect(t('admin.sites.paginationSummary', { page: 1, totalPages: 1, total: 1 }, 1)).toBe(
      'Page 1 of 1 · 1 public site',
    )
    expect(t('admin.sites.paginationSummary', { page: 1, totalPages: 2, total: 25 }, 25)).toBe(
      'Page 1 of 2 · 25 public sites',
    )
    expect(t('monitor.kpi.groupsCount', { count: 1 }, 1)).toBe('1 group')
    expect(t('monitor.kpi.groupsCount', { count: 2 }, 2)).toBe('2 groups')
    expect(t('monitor.feed.allSitesCount', { sites: 1 }, 1)).toBe('1 site')
    expect(t('monitor.feed.allSitesCount', { sites: 2 }, 2)).toBe('2 sites')
    expect(t('monitor.feed.searchHit', { query: 'vip', count: 1 }, 1)).toBe('1 match for “vip”')
    expect(t('monitor.feed.searchHit', { query: 'vip', count: 3 }, 3)).toBe('3 matches for “vip”')
    expect(t('monitor.sites.probeAlertPart', { alerts: 1 }, 1)).toBe('1 alert sent')
    expect(t('monitor.sites.probeAlertPart', { alerts: 2 }, 2)).toBe('2 alerts sent')
    expect(t('monitor.page.summaryCompactSites', { sites: 1 }, 1)).toBe('1 site')
    expect(t('monitor.page.summaryCompactChanged', { changed: 1 }, 1)).toBe('1 group moved today')
    expect(t('monitor.feed.errorSitesSummary', { count: 1 }, 1)).toBe('1 site has a probe error')
    expect(t('monitor.feed.errorSitesSummary', { count: 3 }, 3)).toBe('3 sites have probe errors')
    expect(t('monitor.alertsDialog.deliveriesToggle', { count: 1 }, 1)).toBe('Deliveries (1 channel)')
    expect(t('monitor.alertsDialog.deliveriesToggle', { count: 3 }, 3)).toBe('Deliveries (3 channels)')
    expect(t('monitor.accountDialog.sessionsSummary', { count: 1 }, 1)).toBe('1 active session')
    expect(t('monitor.accountDialog.sessionsSummary', { count: 2 }, 2)).toBe('2 active sessions')
    expect(t('monitor.accountDialog.passwordChangedWithRevoked', { count: 1 }, 1)).toBe(
      'Password updated — signed out 1 other session',
    )
    expect(t('monitor.accountDialog.passwordChangedWithRevoked', { count: 3 }, 3)).toBe(
      'Password updated — signed out 3 other sessions',
    )
  })

  it('defines every static i18n key referenced across src/', () => {
    const sources = import.meta.glob(['../**/*.vue', '../**/*.ts', '!../**/*.test.ts', '!../**/*.spec.ts'], {
      query: '?raw',
      import: 'default',
      eager: true,
    }) as Record<string, string>
    const allKeys = new Set(keys(zh))
    const missing: string[] = []

    for (const [file, content] of Object.entries(sources)) {
      for (const m of content.matchAll(/(?:^|[^\w$])t\(\s*'([a-zA-Z0-9_.]+)'/g)) {
        if (!allKeys.has(m[1]!)) missing.push(`${file}: ${m[1]}`)
      }
      for (const m of content.matchAll(/keypath="([a-zA-Z0-9_.]+)"/g)) {
        if (!allKeys.has(m[1]!)) missing.push(`${file}: ${m[1]}`)
      }
    }

    expect(Object.keys(sources).length).toBeGreaterThan(10)
    expect(missing).toEqual([])
  })
})
