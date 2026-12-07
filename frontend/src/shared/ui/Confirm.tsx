import { useId, useRef, type ReactNode } from 'react'
import { Button } from './Button'

/**
 * A button for an action that can't be undone (a break, self-exclusion, cancelling a cash-out code): it first asks in a
 * dialog that says what will happen. `className` is the button's look (`buttonClass(…)` or the page's own) and
 * `children` its label. The safe choice comes first, so it takes the focus; it sits at the start side, or at the
 * bottom when the buttons stack, as in iOS alerts. Confirming closes the dialog and runs `onConfirm`.
 */
export function Confirm({
  title,
  body,
  confirm,
  dismiss,
  onConfirm,
  disabled,
  className,
  children,
}: {
  title: string
  body: string
  confirm: string
  dismiss: string
  onConfirm: () => void
  disabled?: boolean
  className: string
  children: ReactNode
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const close = () => dialog.current?.close()

  return (
    <>
      <button type="button" aria-haspopup="dialog" disabled={disabled} onClick={() => dialog.current?.showModal()} className={className}>
        {children}
      </button>
      <dialog
        ref={dialog}
        aria-labelledby={titleId}
        // A click on the dialog itself (not its content) is a click on the backdrop.
        onClick={(event) => event.target === event.currentTarget && close()}
        className="dialog-motion dialog-pop fixed inset-0 z-30 m-auto h-fit w-[min(420px,calc(100%-32px))] max-w-none rounded-[22px] border border-zinc-800 bg-surface p-0 text-zinc-100 backdrop:bg-black/70"
      >
        <div className="flex flex-col gap-2 p-6">
          <h2 id={titleId} className="font-display text-28 font-black uppercase leading-none">
            {title}
          </h2>
          <p className="text-15 text-zinc-300">{body}</p>
          <div className="mt-4 flex flex-col-reverse gap-2.5 sm:flex-row">
            <Button variant="outline" onClick={close} className="sm:flex-1">
              {dismiss}
            </Button>
            <Button
              onClick={() => {
                close()
                onConfirm()
              }}
              className="sm:flex-1"
            >
              {confirm}
            </Button>
          </div>
        </div>
      </dialog>
    </>
  )
}
