import type { ReactNode } from 'react'
import { cn } from '@/shared/lib/cn'
import { Icon, type IconName } from './Icon'

const tones = {
  danger: { box: 'border-danger-line bg-danger-tint', icon: 'text-brand-light', body: 'text-red-200', role: 'alert', defaultIcon: 'alert' },
  success: { box: 'border-green-800 bg-success-tint', icon: 'text-green-400', body: 'text-green-200', role: 'status', defaultIcon: 'checkCircle' },
} as const

type AlertProps = { tone: keyof typeof tones; title: ReactNode; icon?: IconName; children?: ReactNode }

export function Alert({ tone, title, icon, children }: AlertProps) {
  const t = tones[tone]
  return (
    <div role={t.role} className={cn('flex gap-3.5 rounded-2xl border px-[18px] py-4', t.box)}>
      <Icon name={icon ?? t.defaultIcon} size={24} className={cn('mt-px shrink-0', t.icon)} />
      <div className="flex flex-col gap-1 text-15 leading-snug">
        <strong className="text-17 text-white">{title}</strong>
        {children && <span className={t.body}>{children}</span>}
      </div>
    </div>
  )
}
