import 'i18next'
import type { en } from './en'

// Makes t('…') type-checked against the English dictionary.
declare module 'i18next' {
  interface CustomTypeOptions {
    defaultNS: 'translation'
    resources: { translation: typeof en }
  }
}
