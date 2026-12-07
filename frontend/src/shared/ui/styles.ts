/**
 * Press feedback for tappable controls: phones never get hover, so without it nothing reacts under the finger.
 * Shrinks slightly unless the user asked for reduced motion; pair it with an `active:` colour so that case still sees a change.
 */
export const press = 'transition motion-safe:active:scale-[0.97]'

/** Small uppercase label above a group ("Amount to add", "Recent additions"). */
export const eyebrow = 'text-13 font-extrabold uppercase tracking-[1.6px] text-zinc-400'

/** Text input in back-office and account forms (48px). */
export const input =
  'h-12 w-full rounded-xl border border-zinc-700 bg-ground px-3.5 text-base text-zinc-100 outline-none placeholder:text-zinc-500 focus:ring-2 focus:ring-brand-light/60'

/** Label sitting above an input. */
export const label = 'flex flex-col gap-2 text-sm font-bold'
