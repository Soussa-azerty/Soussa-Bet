import { useTranslation } from 'react-i18next'
import type { TagTone } from '@/shared/ui/Tag'

export type Movement = 'sent' | 'added' | 'returned' | 'received'

/** One colour per movement type, the same on every screen. */
export const movementTone: Record<Movement, TagTone> = {
  sent: 'sent',
  added: 'light',
  returned: 'outline',
  received: 'light',
}

/** Names a side of a transfer: the owner reserve and new funds are words; accounts keep their names ("SA-01 · Tunis North"). */
export function useParty() {
  const { t } = useTranslation()
  return (party: string) => {
    if (party === 'reserve') return t('backOffice.ownerReserve')
    if (party === 'newFunds') return t('backOffice.ledger.details.newFunds')
    return party
  }
}
