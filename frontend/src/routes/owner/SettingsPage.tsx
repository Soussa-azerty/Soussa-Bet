import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useSaveSettings, useSettings, type Settings } from '@/features/office/queries'
import { useFormat } from '@/i18n/useFormat'
import { PageBody, PageHeader } from '@/layouts/BackOfficeLayout'
import { ApiError, errorKey } from '@/shared/api/client'
import { fromMillimes, toMillimes } from '@/shared/api/money'
import { Alert } from '@/shared/ui/Alert'
import { Button } from '@/shared/ui/Button'
import { buttonClass } from '@/shared/ui/buttonClass'
import { Card } from '@/shared/ui/Card'
import { CheckChip, Toggle } from '@/shared/ui/Choice'
import { StatusDot } from '@/shared/ui/Tag'
import { TextField } from '@/shared/ui/TextField'

const allProducts = ['sports', 'casino', 'liveCasino'] as const

/** Owner-wide rules: cashback, sign-in, counters, sports betting, SMS and password resets (GET/PUT /office/settings). An empty field stays a placeholder (null) until the owner decides. */
export default function SettingsPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const loaded = useSettings()
  const save = useSaveSettings()
  const [draft, setDraft] = useState<Settings | null>(null)
  const [failed, setFailed] = useState<{ key: ReturnType<typeof errorKey>; field?: string } | null>(null)
  // What the person typed, kept as typed (a formatted value would rewrite "1" as "1.000" mid-entry).
  const [texts, setTexts] = useState<Record<string, string>>({})
  if (!loaded.data) return loaded.error ? <Alert tone="danger" title={t(errorKey(loaded.error))} /> : null
  const s = draft ?? loaded.data.settings
  const edit = (next: Settings) => {
    setDraft(next)
    setFailed(null)
    save.reset()
  }
  const set = <K extends keyof Settings>(section: K, patch: Partial<Settings[K]>) => edit({ ...s, [section]: { ...s[section], ...patch } })
  // Typed numbers in the person's locale; empty means not decided yet.
  const num = (text: string) => (text.trim() === '' ? null : f.parse(text))
  const typed = (key: string, shown: string) => texts[key] ?? shown
  const type = (key: string, text: string) => setTexts({ ...texts, [key]: text })
  // A number keyed by its API field, so the API's refusal shows on it. Empty means no limit, so a typo goes as -1, which
  // the API refuses: it never lifts a limit.
  const numberField = (key: string, label: string, saved: number | null, write: (value: number | null) => void, unit?: string) => (
    <TextField
      compact
      label={label}
      inputMode="decimal"
      placeholder="[N]"
      value={typed(key, saved === null ? '' : f.count(saved))}
      onChange={(event) => {
        type(key, event.target.value)
        const value = num(event.target.value)
        write(Number.isNaN(value) ? -1 : value)
      }}
      error={failed?.field === key ? t('common.validation.range') : undefined}
      trailing={unit && <Unit>{unit}</Unit>}
    />
  )
  // Drops products that no longer exist (virtuals, removed in M10) so an old saved list still saves.
  const products = (s.cashback.products ?? []).filter((p) => (allProducts as readonly string[]).includes(p))

  return (
    <>
      <PageHeader title={t('backOffice.nav.settings')}>
        <Button type="submit" form="owner-settings" size="lg" disabled={save.isPending}>
          {t('owner.settings.save')}
        </Button>
      </PageHeader>
      <PageBody>
        {save.isSuccess && <Alert tone="success" title={t('owner.settings.saved')} />}
        {failed && <Alert tone="danger" title={t(failed.key)}>{failed.field}</Alert>}
        <form
          id="owner-settings"
          noValidate
          onSubmit={(event) => {
            event.preventDefault()
            save.mutate({ ...s, cashback: { ...s.cashback, products: s.cashback.products && products } }, {
              onSuccess: (body) => setDraft(body.settings),
              onError: (e) => {
                const fields = e instanceof ApiError ? (e.details as { fields?: Record<string, string> } | undefined)?.fields : undefined
                setFailed({ key: errorKey(e), field: fields && Object.keys(fields).join(', ') })
              },
            })
          }}
          className="grid grid-cols-[repeat(auto-fit,minmax(min(420px,100%),1fr))] items-start gap-[18px]"
        >
          <SettingsCard title={t('owner.settings.cashback.title')} body={t('owner.settings.cashback.body')}>
            <div className="grid grid-cols-2 gap-3">
              {numberField(
                'cashback.rateBP',
                t('owner.settings.cashback.rate'),
                s.cashback.rateBP === null ? null : s.cashback.rateBP / 100,
                (pct) => set('cashback', { rateBP: pct === null ? null : Math.round(pct * 100) }),
                '%',
              )}
              <TextField
                compact
                label={t('owner.settings.cashback.paidAt')}
                placeholder="[TIME]"
                value={s.cashback.payoutAt ?? ''}
                onChange={(event) => set('cashback', { payoutAt: event.target.value.trim() || null })}
                error={failed?.field === 'cashback.payoutAt' ? t('common.validation.range') : undefined}
              />
            </div>
            <fieldset className="flex flex-wrap gap-2.5">
              <legend className="mb-2.5 text-sm font-bold">{t('owner.settings.cashback.products')}</legend>
              {allProducts.map((product) => (
                <CheckChip
                  key={product}
                  label={t(`common.nav.${product}`)}
                  checked={products.includes(product)}
                  onChange={(on) => set('cashback', { products: on ? [...products, product] : products.filter((p) => p !== product) })}
                />
              ))}
            </fieldset>
          </SettingsCard>

          <SettingsCard title={t('owner.settings.signIn.title')} body={t('owner.settings.signIn.body')}>
            <Toggle
              label={t('owner.settings.signIn.oneDevice')}
              description={t('owner.settings.signIn.oneDeviceBody')}
              checked={s.signIn.oneDevice}
              onChange={(oneDevice) => set('signIn', { oneDevice })}
            />
            <Toggle label={t('owner.settings.signIn.oneIp')} description={t('owner.settings.signIn.oneIpBody')} checked={s.signIn.oneIp} onChange={(oneIp) => set('signIn', { oneIp })} />
            <fieldset className="flex flex-col gap-2.5 rounded-[14px] border border-zinc-800 bg-ground px-4 py-3.5">
              <legend className="px-1.5 text-sm font-bold">{t('owner.settings.signIn.secondDevice')}</legend>
              <RadioLine
                name="second-device"
                checked={s.signIn.secondDevice === 'refuse'}
                onChange={() => set('signIn', { secondDevice: 'refuse' })}
                label={t('owner.settings.signIn.refuse')}
                body={t('owner.settings.signIn.refuseBody')}
              />
              <RadioLine
                name="second-device"
                checked={s.signIn.secondDevice === 'kick'}
                onChange={() => set('signIn', { secondDevice: 'kick' })}
                label={t('owner.settings.signIn.kick')}
                body={t('owner.settings.signIn.kickBody')}
              />
            </fieldset>
          </SettingsCard>

          <SettingsCard title={t('owner.settings.counters.title')} body={t('owner.settings.counters.body')}>
            <div className="grid grid-cols-2 gap-3">
              {numberField(
                'counters.dailyCashOutLimitMillimes',
                t('owner.settings.counters.dailyCashOut'),
                s.counters.dailyCashOutLimitMillimes === null ? null : fromMillimes(s.counters.dailyCashOutLimitMillimes),
                (tnd) => set('counters', { dailyCashOutLimitMillimes: tnd === null ? null : toMillimes(tnd) }),
                t('common.tnd'),
              )}
              {numberField(
                'counters.codeValidHours',
                t('owner.settings.counters.codeValid'),
                s.counters.codeValidHours,
                (hours) => set('counters', { codeValidHours: hours === null ? null : Math.round(hours) }),
                t('owner.settings.counters.hours'),
              )}
            </div>
          </SettingsCard>

          <SettingsCard title={t('owner.settings.betting.title')} body={t('owner.settings.betting.body')}>
            <div className="grid grid-cols-2 gap-3">
              {numberField(
                'betting.maxStakeMillimes',
                t('owner.settings.betting.maxStake'),
                s.betting.maxStakeMillimes === null ? null : fromMillimes(s.betting.maxStakeMillimes),
                (tnd) => set('betting', { maxStakeMillimes: tnd === null ? null : toMillimes(tnd) }),
                t('common.tnd'),
              )}
              {numberField(
                'betting.maxPayoutMillimes',
                t('owner.settings.betting.maxPayout'),
                s.betting.maxPayoutMillimes === null ? null : fromMillimes(s.betting.maxPayoutMillimes),
                (tnd) => set('betting', { maxPayoutMillimes: tnd === null ? null : toMillimes(tnd) }),
                t('common.tnd'),
              )}
              {numberField(
                'betting.liveDelaySeconds',
                t('owner.settings.betting.liveDelay'),
                s.betting.liveDelaySeconds,
                (seconds) => set('betting', { liveDelaySeconds: seconds === null ? null : Math.round(seconds) }),
                t('owner.settings.betting.seconds'),
              )}
              {numberField(
                'betting.cashOutMarginBP',
                t('owner.settings.betting.cashOutMargin'),
                s.betting.cashOutMarginBP === null ? null : s.betting.cashOutMarginBP / 100,
                (pct) => set('betting', { cashOutMarginBP: pct === null ? null : Math.round(pct * 100) }),
                '%',
              )}
            </div>
          </SettingsCard>

          <SettingsCard title={t('owner.settings.sms.title')} body={t('owner.settings.sms.body')}>
            {numberField('sms.perMobilePerDay', t('owner.settings.sms.perMobile'), s.sms.perMobilePerDay, (count) =>
              set('sms', { perMobilePerDay: count === null ? null : Math.round(count) }),
            )}
            <fieldset className="flex flex-col gap-2.5 rounded-[14px] border border-zinc-800 bg-ground px-4 py-3.5">
              <legend className="px-1.5 text-sm font-bold">{t('owner.settings.sms.reset')}</legend>
              <RadioLine
                name="password-reset"
                checked={s.passwordReset.mode === 'auto'}
                onChange={() => set('passwordReset', { mode: 'auto' })}
                label={t('owner.settings.sms.auto')}
                body={t('owner.settings.sms.autoBody')}
              />
              <RadioLine
                name="password-reset"
                checked={s.passwordReset.mode === 'queue'}
                onChange={() => set('passwordReset', { mode: 'queue' })}
                label={t('owner.settings.sms.queue')}
                body={t('owner.settings.sms.queueBody')}
              />
            </fieldset>
          </SettingsCard>

          <SettingsCard title={t('owner.settings.account.title')}>
            <div className="flex items-center justify-between gap-3 rounded-[14px] border border-zinc-800 bg-ground px-4 py-3.5">
              <SettingText label={t('owner.settings.account.currency')} body={t('owner.settings.account.currencyBody')} />
              <span className="text-base font-extrabold">TND</span>
            </div>
            <div className="flex min-h-[52px] items-center justify-between gap-3">
              <SettingText label={t('owner.settings.account.twoStep')} body={t('owner.settings.account.twoStepBody')} />
              <span className="inline-flex items-center gap-1.5 rounded-full bg-success-tint px-2.5 py-[5px] text-13 font-bold text-green-400">
                <StatusDot tone="on" />
                {t('owner.settings.account.on')}
              </span>
            </div>
            <div className="flex min-h-[52px] items-center justify-between gap-3">
              <SettingText label={t('owner.settings.account.password')} body={t('owner.settings.account.passwordBody')} />
              <Link to="/owner/settings/password" className={buttonClass({ variant: 'outline', size: 'sm' })}>
                {t('owner.settings.account.change')}
              </Link>
            </div>
          </SettingsCard>
        </form>
      </PageBody>
    </>
  )
}

function SettingsCard({ title, body, children }: { title: string; body?: string; children: ReactNode }) {
  return (
    <Card className="flex flex-col gap-4 p-5">
      <div className="flex flex-col gap-1">
        <h2 className="text-19 font-extrabold">{title}</h2>
        {body && <p className="text-sm text-zinc-400">{body}</p>}
      </div>
      {children}
    </Card>
  )
}

function SettingText({ label, body }: { label: string; body: string }) {
  return (
    <span className="flex flex-col">
      <span className="text-15 font-bold">{label}</span>
      <span className="text-13 text-zinc-400">{body}</span>
    </span>
  )
}

function RadioLine({ name, label, body, checked, onChange }: { name: string; label: string; body: string; checked: boolean; onChange: () => void }) {
  return (
    <label className="flex cursor-pointer items-start gap-2.5 text-15">
      <input type="radio" name={name} checked={checked} onChange={onChange} className="mt-0.5 size-[18px] shrink-0 accent-brand" />
      <span className="flex flex-col">
        <span className="font-bold">{label}</span>
        <span className="text-13 text-zinc-400">{body}</span>
      </span>
    </label>
  )
}

function Unit({ children }: { children: ReactNode }) {
  return <span className="flex items-center pe-3.5 font-bold text-zinc-400">{children}</span>
}
