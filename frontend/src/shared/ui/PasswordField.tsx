import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Icon } from './Icon'
import { TextField, type TextFieldProps } from './TextField'

export function PasswordField(props: Omit<TextFieldProps, 'type' | 'trailing'>) {
  const { t } = useTranslation()
  const [visible, setVisible] = useState(false)

  return (
    <TextField
      {...props}
      type={visible ? 'text' : 'password'}
      trailing={
        <button
          type="button"
          onClick={() => setVisible((v) => !v)}
          aria-label={t('common.showPassword')}
          aria-pressed={visible}
          className="flex w-14 shrink-0 items-center justify-center text-zinc-400 hover:text-zinc-100"
        >
          <Icon name={visible ? 'eyeOff' : 'eye'} size={22} />
        </button>
      }
    />
  )
}
