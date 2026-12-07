import type { ReactNode } from 'react'
import { SlipContext, useSlipState } from './slip'

/** One bet slip for every page under PlayerLayout, so picks follow the player from Sports to In-play. */
export function BetSlipProvider({ children }: { children: ReactNode }) {
  return <SlipContext value={useSlipState()}>{children}</SlipContext>
}
