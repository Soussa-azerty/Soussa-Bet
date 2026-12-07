import { useTranslation } from 'react-i18next'
import { OfficeLedger } from '@/features/ledger/OfficeLedger'

/** The counter's own record (piece 6): its float's top-ups, cash-outs and transfers (GET /office/ledger, its own scope). */
export default function LedgerPage() {
  const { t } = useTranslation()
  return (
    <OfficeLedger
      note={t('backOffice.ledger.locked')}
      chips={{
        all: { label: t('admin.ledgerFilters.all'), events: null },
        topUps: { label: t('admin.ledgerFilters.topUps'), events: ['TP'] },
        cashOuts: { label: t('admin.ledgerFilters.cashOuts'), events: ['WD', 'CC'] },
        transfers: { label: t('admin.ledgerFilters.transfers'), events: ['TX', 'RQ'] },
      }}
    />
  )
}
