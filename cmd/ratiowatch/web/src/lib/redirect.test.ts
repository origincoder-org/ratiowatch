import { describe, expect, it } from 'vitest'
import { SiteLanguage } from '@/config/locale'
import { PreviewProtocol } from '@/config/monitor'
import {
  buildAppPrefillQuery,
  buildHomeAuthUrl,
  buildHomeUrl,
  extractSitePrefill,
  sanitizeRedirectPath,
} from './redirect'

describe('sanitizeRedirectPath', () => {
  it('accepts safe same-site /app console paths', () => {
    expect(sanitizeRedirectPath('/app')).toBe('/app')
    expect(sanitizeRedirectPath('/app/monitors')).toBe('/app/monitors')
    expect(sanitizeRedirectPath('/app?prefill_host=relay.example.io')).toBe(
      '/app?prefill_host=relay.example.io',
    )
    expect(sanitizeRedirectPath('/app?site=1#feed')).toBe('/app?site=1#feed')
  })

  it.each([
    '',
    '/',
    '/?foo=1',
    '/#top',
    '/en',
    '/guide',
    '/application',
    '/login',
    '/login/',
    '/login?next=1',
    '/login#form',
    '/register',
    '/register/',
    '/register?foo=1',
    '/app/../login',
    '/app/../app',
    '/app/../register?host=a.com',
    '//evil.com',
    '//evil.com/app',
    '/\\evil.com',
    'https://evil.com/app',
    'http://evil.com',
    'http://local.invalid/app',
    'javascript:alert(1)',
    '/app\r\nSet-Cookie: a=1',
    '/app\nfoo',
    '/\t/evil.com',
    '/app\u0000',
    '/app\u007f',
    'app',
    null,
    undefined,
  ])('falls back to /app for unsafe or disallowed target %j', (raw) => {
    expect(sanitizeRedirectPath(raw)).toBe('/app')
  })
})

describe('prefill query helpers', () => {
  it('normalizes homepage host/protocol params for /app', () => {
    const prefill = extractSitePrefill({
      host: 'https://Relay.Example.com/keys',
      protocol: 'sub2api',
      ratio_path: '/api/v1/model-plaza',
    })
    expect(prefill).toEqual({
      host: 'relay.example.com',
      protocol: PreviewProtocol.Sub2API,
      ratioPath: '/api/v1/model-plaza',
    })

    expect(buildAppPrefillQuery({ host: 'https://relay.example.com/keys', protocol: 'auto' })).toEqual({
      prefill_host: 'relay.example.com',
      prefill_protocol: 'auto',
    })
  })

  it('ignores invalid protocol and non-leading-slash path', () => {
    expect(extractSitePrefill({ host: 'relay.example.io', protocol: 'evil', ratio_path: 'bad' })).toEqual({
      host: 'relay.example.io',
      protocol: undefined,
      ratioPath: undefined,
    })
    expect(buildAppPrefillQuery({})).toBeNull()
  })
})

describe('home auth modal URL builders', () => {
  it('builds localized homepage URL without modal query params', () => {
    expect(buildHomeUrl(SiteLanguage.Chinese)).toBe('/')
    expect(buildHomeUrl(SiteLanguage.English)).toBe('/en')
  })

  it('builds Chinese and English homepage auth modal URLs with safe redirect', () => {
    const zhUrl = new URL(
      buildHomeAuthUrl('login', SiteLanguage.Chinese, { redirect: '/app?site=2#feed' }),
      'https://local.invalid',
    )
    expect(zhUrl.pathname).toBe('/')
    expect(zhUrl.searchParams.get('auth')).toBe('login')
    expect(zhUrl.searchParams.get('redirect')).toBe('/app?site=2#feed')

    const enUrl = new URL(
      buildHomeAuthUrl('register', SiteLanguage.English, { redirect: '/app' }),
      'https://local.invalid',
    )
    expect(enUrl.pathname).toBe('/en')
    expect(enUrl.searchParams.get('auth')).toBe('register')
    expect(enUrl.searchParams.get('redirect')).toBe('/app')
  })

  it('preserves normalized prefill query params across /login and /register', () => {
    const target = new URL(
      buildHomeAuthUrl('register', SiteLanguage.Chinese, {
        host: 'https://cn.relay.example.com/console',
        protocol: 'newapi',
        ratio_path: '/api/pricing',
      }),
      'https://local.invalid',
    )
    expect(target.pathname).toBe('/')
    expect(target.searchParams.get('auth')).toBe('register')
    expect(target.searchParams.get('host')).toBe('cn.relay.example.com')
    expect(target.searchParams.get('protocol')).toBe('newapi')
    expect(target.searchParams.get('ratio_path')).toBe('/api/pricing')
    expect(target.searchParams.get('redirect')).toBeNull()
  })

  it.each([
    'https://evil.com/app',
    '//evil.com/app',
    '/login',
    '/register',
    '/app/../login',
    '/guide',
    'javascript:alert(1)',
    '/app\r\nX-Injected: 1',
  ])('drops unsafe redirect target %j when building homepage auth URL', (unsafeRedirect) => {
    const target = new URL(
      buildHomeAuthUrl('login', SiteLanguage.English, { redirect: unsafeRedirect }),
      'https://local.invalid',
    )
    expect(target.pathname).toBe('/en')
    expect(target.searchParams.get('auth')).toBe('login')
    expect(target.searchParams.get('redirect')).toBeNull()
  })

  it('drops invalid protocol and non-leading-slash ratio_path in homepage auth URL', () => {
    const target = new URL(
      buildHomeAuthUrl('register', SiteLanguage.Chinese, {
        host: 'relay.example.io',
        protocol: 'invalid',
        ratio_path: 'no-leading-slash',
      }),
      'https://local.invalid',
    )
    expect(target.searchParams.get('host')).toBe('relay.example.io')
    expect(target.searchParams.get('protocol')).toBeNull()
    expect(target.searchParams.get('ratio_path')).toBeNull()
  })
})
