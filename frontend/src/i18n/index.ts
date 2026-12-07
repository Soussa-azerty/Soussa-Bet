import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import { ar } from './ar'
import { en } from './en'
import { fr } from './fr'

export const languages = {
  en: { name: 'English', dir: 'ltr', locale: 'en-GB' },
  fr: { name: 'Français', dir: 'ltr', locale: 'fr-TN' },
  ar: { name: 'العربية', dir: 'rtl', locale: 'ar-TN' },
} as const
export type Language = keyof typeof languages

const STORAGE_KEY = 'language'

export const isLanguage = (value: unknown): value is Language => typeof value === 'string' && Object.hasOwn(languages, value)

function savedLanguage(): Language {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (isLanguage(saved)) return saved
  } catch {
    // Storage blocked (private mode): start in English.
  }
  return 'en'
}

// Registered before init so the first language also sets <html lang dir>.
i18n.on('languageChanged', (lng) => {
  if (!isLanguage(lng)) return
  document.documentElement.lang = lng
  document.documentElement.dir = languages[lng].dir
  try {
    localStorage.setItem(STORAGE_KEY, lng)
  } catch {
    // Not remembered next visit, but the switch still applies now.
  }
})

void i18n.use(initReactI18next).init({
  resources: { en: { translation: en }, fr: { translation: fr }, ar: { translation: ar } },
  lng: savedLanguage(),
  fallbackLng: 'en',
  interpolation: { escapeValue: false }, // React already escapes.
})

export default i18n
