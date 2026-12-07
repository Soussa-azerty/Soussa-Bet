import { useTranslation } from 'react-i18next'
import { OfficeLedger } from '@/features/ledger/OfficeLedger'

/** Everything that happened in the network: money, funds requests, password resets and refused sign-ins (GET /office/ledger). */
export default function LedgerPage() {
  const { t } = useTranslation()
  return (
    <OfficeLedger
      search
      note={t('backOffice.ledger.locked')}
      chips={{
        all: { label: t('owner.ledgerFilters.all'), events: null },
        funds: { label: t('owner.ledgerFilters.funds'), events: ['TX', 'TP', 'DP', 'WD', 'CC', 'CB', 'RQ'] },
        passwords: { label: t('owner.ledgerFilters.passwords'), events: ['PW', 'SI'] },
      }}
    />
  )
}
