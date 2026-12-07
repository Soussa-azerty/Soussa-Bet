import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { usePatchMe, useMe, type Me, type MePatch } from '@/features/player/account'
import { isLanguage, languages } from '@/i18n'
import { useFormat } from '@/i18n/useFormat'
import { PlayerTitle } from '@/layouts/AccountLayout'
import { errorKey } from '@/shared/api/client'
import { ltr } from '@/shared/lib/bidi'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { Card } from '@/shared/ui/Card'
import { SelectField } from '@/shared/ui/Fields'
import { Icon } from '@/shared/ui/Icon'
import { TextField } from '@/shared/ui/TextField'

type Editable = { email: string; address: string; language: Me['language']; oddsFormat: Me['oddsFormat'] }
const editable = (me: Me): Editable => ({ email: me.email ?? '', address: me.address ?? '', language: me.language, oddsFormat: me.oddsFormat })

/** Personal details: identity locked once checked (brief §04), the player's counter, editable contact and preferences. */
export default function PersonalPage() {
  const { t } = useTranslation()
  const me = useMe()
  return (
    <>
      <PlayerTitle title={t('account.nav.personal')} intro={t('account.personal.intro')} />
      {me.error && <Alert tone="danger" title={t(errorKey(me.error))} />}
      {me.data && <Personal me={me.data} />}
    </>
  )
}

function Personal({ me }: { me: Me }) {
  const { t, i18n } = useTranslation()
  const f = useFormat()
  const patch = usePatchMe()
  const [form, setForm] = useState<Editable>(() => editable(me))
  const [saved, setSaved] = useState(false)
  const set = (change: Partial<Editable>) => {
    setForm({ ...form, ...change })
    setSaved(false)
  }
  const identity = [
    [t('account.personal.fullName'), me.name],
    [t('account.personal.dob'), me.dob ? f.date(`${me.dob}T12:00:00Z`) : '—'],
    [t('account.personal.governorate'), me.governorate ?? '—'],
  ]
  const digits = me.mobile.replace(/^\+216/, '')

  return (
    <>
      <div className="flex flex-wrap gap-[18px]">
        <Card aria-labelledby="identity" className="flex min-w-0 flex-[3_1_380px] flex-col gap-4 px-[22px] py-5">
          <div className="flex items-center justify-between gap-3">
            <h2 id="identity" className="text-xl font-extrabold">
              {t('account.personal.identity')}
            </h2>
            <span className="inline-flex items-center gap-1.5 rounded-full bg-line px-2.5 py-1 text-13 font-bold text-zinc-400">
              <Icon name="lock" size={14} />
              {t('account.personal.locked')}
            </span>
          </div>
          <dl className="grid grid-cols-2 gap-x-6 gap-y-4">
            {identity.map(([label, value]) => (
              <div key={label}>
                <dt className="text-sm text-zinc-400">{label}</dt>
                <dd className="mt-1 text-lg font-bold">{value}</dd>
              </div>
            ))}
          </dl>
        </Card>

        <Card aria-labelledby="your-counter" className="flex min-w-0 flex-[2_1_260px] flex-col gap-3.5 px-[22px] py-5">
          <h2 id="your-counter" className="text-xl font-extrabold">
            {t('account.personal.counter')}
          </h2>
          <div className="flex items-center gap-3">
            <span className="flex size-[46px] shrink-0 items-center justify-center rounded-xl bg-brand">
              <Icon name="store" size={24} />
            </span>
            <span className="flex flex-col gap-0.5">
              <strong className="text-lg">
                {me.counter.id} · {me.counter.name}
              </strong>
              <span className="text-sm text-zinc-400">{t('account.personal.counterNote')}</span>
            </span>
          </div>
          <p className="text-15 leading-snug text-zinc-300">
            {me.counter.address}
            <br />
            {me.counter.openingHours}
          </p>
        </Card>
      </div>

      <Card>
        <form
          aria-labelledby="contact"
          onSubmit={(event) => {
            event.preventDefault()
            // Only what changed, and only the fields a player may change (name, birth date, governorate are locked).
            const was = editable(me)
            const body: MePatch = {}
            if (form.email.trim() !== was.email) body.email = form.email.trim()
            if (form.address.trim() !== was.address && form.address.trim()) body.address = form.address.trim()
            if (form.language !== was.language) body.language = form.language
            if (form.oddsFormat !== was.oddsFormat) body.oddsFormat = form.oddsFormat
            patch.mutate(body, {
              onSuccess: () => {
                if (body.language) void i18n.changeLanguage(body.language) // the page follows only a language the player picked
                setSaved(true)
              },
            })
          }}
          onReset={(event) => {
            event.preventDefault()
            setForm(editable(me))
            setSaved(false)
            patch.reset()
          }}
          className="flex flex-col gap-[18px] p-[22px]"
        >
          <h2 id="contact" className="text-xl font-extrabold">
            {t('account.personal.contact')}
          </h2>
          <div className="grid gap-x-[18px] gap-y-4 sm:grid-cols-2">
            <div className="flex flex-col gap-2">
              <span className="text-15 font-bold">{t('auth.mobile')}</span>
              <span className="flex h-[52px] items-center justify-between gap-2.5 rounded-[14px] border border-zinc-800 bg-surface-2 px-3.5 text-17 text-zinc-300">
                {ltr(`+216 ${digits.slice(0, 2)} ${digits.slice(2, 5)} ${digits.slice(5)}`)}
                <span className="inline-flex items-center gap-1 rounded-full bg-success-tint px-2 py-1 text-13 font-extrabold text-green-400">
                  <Icon name="check" size={13} />
                  {t('account.personal.verified')}
                </span>
              </span>
              <span className="text-sm text-zinc-400">{t('account.personal.mobileNote')}</span>
            </div>
            <TextField label={t('account.personal.email')} type="email" value={form.email} onChange={(event) => set({ email: event.target.value })} />
            <TextField className="sm:col-span-2" label={t('account.personal.address')} value={form.address} onChange={(event) => set({ address: event.target.value })} />
            <SelectField large label={t('common.language')} value={form.language} onChange={(event) => isLanguage(event.target.value) && set({ language: event.target.value })}>
              {Object.entries(languages).map(([code, { name }]) => (
                <option key={code} value={code} lang={code}>
                  {name}
                </option>
              ))}
            </SelectField>
            <SelectField
              large
              label={t('account.personal.oddsFormat')}
              value={form.oddsFormat}
              onChange={(event) => set({ oddsFormat: event.target.value === 'fractional' ? 'fractional' : 'decimal' })}
            >
              <option value="decimal">{t('account.personal.decimal')}</option>
              <option value="fractional">{t('account.personal.fractional')}</option>
            </SelectField>
          </div>
          {saved && <Alert tone="success" title={t('account.saved')} />}
          {patch.error && <Alert tone="danger" title={t(errorKey(patch.error))} />}
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-zinc-800 pt-4">
            <span className="text-15 text-zinc-400">
              {t('account.personal.currency')} <strong className="text-zinc-100">{t('account.personal.currencyValue')}</strong>
            </span>
            <span className="flex gap-2.5">
              <Button type="reset" variant="outline" size="lg">
                {t('account.cancel')}
              </Button>
              <Button type="submit" size="lg" disabled={patch.isPending}>
                {t('account.save')}
              </Button>
            </span>
          </div>
        </form>
      </Card>
    </>
  )
}
