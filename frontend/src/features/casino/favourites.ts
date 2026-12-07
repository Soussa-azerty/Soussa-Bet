import { useMemo } from 'react'
import { useFavourites as useStarred, useToggleFavourite } from '@/features/player/account'

/** The player's favourite games (slugs), from their account; none while signed out. Shared by every heart and the casino's Favourites filter. */
export function useFavourites() {
  const { data } = useStarred()
  return useMemo(() => new Set(data?.slugs ?? []), [data])
}

/** Stars or unstars a game for the signed-in player (twice changes nothing on the server). */
export function useFavouriteToggle() {
  const starred = useFavourites()
  const toggle = useToggleFavourite()
  return (slug: string) => toggle.mutate({ slug, on: !starred.has(slug) })
}
