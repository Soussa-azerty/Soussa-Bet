import { useTranslation } from 'react-i18next'
import { OfficeLedger } from '@/features/ledger/OfficeLedger'

/** This region's record: transfers, requests, sign-ins and resets of its admins (GET /office/ledger). */
export default function LedgerPage() {
  const { t } = useTranslation()
  return (
    <OfficeLedger
      note={t('backOffice.ledger.lockedShared')}
      chips={{
        all: { label: t('superAdmin.ledgerFilters.all'), events: null },
        funds: { label: t('superAdmin.ledgerFilters.funds'), events: ['TX', 'TP'] },
        requests: { label: t('superAdmin.ledgerFilters.requests'), events: ['RQ'] },
        admins: { label: t('superAdmin.ledgerFilters.admins'), events: ['PW', 'SI'] },
      }}
    />
  )
}
