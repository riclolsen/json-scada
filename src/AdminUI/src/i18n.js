import { createI18n } from 'vue-i18n'
import { getUserSetting } from './lib/viewerHelpers'

export const STORAGE_KEY = 'user-locale'
const locales = import.meta.glob('./locales/*.json', { import: 'default' })
const loader = (locale) => locales['./locales/' + locale + '.json']

// Per user, or this browser's last choice before sign-in.
export function getStoredLocale() {
  const locale = getUserSetting(STORAGE_KEY)
  return loader(locale) ? locale : 'en'
}

export async function setupI18n() {
  const locale = getStoredLocale()
  const languages = new Set(['en', locale])
  const messages = await Promise.all(
    [...languages].map(async (key) => [key, await loader(key)()])
  )
  document.documentElement.lang = locale
  return createI18n({
    legacy: false,
    locale,
    fallbackLocale: 'en',
    messages: Object.fromEntries(messages),
  })
}

export async function ensureLocale(i18n, locale) {
  if (!i18n.availableLocales.includes(locale)) {
    i18n.setLocaleMessage(locale, await loader(locale)())
  }
}
