import { useEffect, useRef } from 'react'

declare global {
  interface Window {
    turnstile?: {
      render: (element: HTMLElement, options: { sitekey: string; callback: (token: string) => void; 'expired-callback'?: () => void }) => string
      remove: (widgetId: string) => void
    }
  }
}

/**
 * Cloudflare Turnstile for the public forms (log in, sign-up, password reset). Without VITE_TURNSTILE_SITE_KEY (dev,
 * tests, until Terraform outputs the key) it renders nothing and sends no token: the API skips the check in dev only.
 * A token works once: give it `key={mutation.submittedAt}`, so each submit remounts it and the next try has a new one.
 * The script loads from challenges.cloudflare.com only when a key is set (the CSP allows that origin).
 */
export function Turnstile({ onToken }: { onToken: (token: string) => void }) {
  const siteKey = import.meta.env.VITE_TURNSTILE_SITE_KEY as string | undefined
  const box = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!siteKey) return
    let widget: string | undefined
    let gone = false
    const mount = () => {
      if (gone || !box.current || !window.turnstile) return
      widget = window.turnstile.render(box.current, { sitekey: siteKey, callback: onToken, 'expired-callback': () => onToken('') })
    }
    if (window.turnstile) mount()
    else {
      const script = document.createElement('script')
      script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
      script.async = true
      script.onload = mount
      document.head.append(script)
    }
    return () => {
      gone = true
      if (widget) window.turnstile?.remove(widget)
    }
  }, [siteKey, onToken])

  return siteKey ? <div ref={box} className="min-h-[65px]" /> : null
}
