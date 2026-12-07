import { createContext, useContext, useEffect, useRef } from 'react'

/** The events GET /api/stream sends (openapi `/stream`). */
export type StreamEventName = 'price' | 'market' | 'wallet' | 'bet' | 'notification'
export const streamEventNames: StreamEventName[] = ['price', 'market', 'wallet', 'bet', 'notification']

export type StreamListener = (data: unknown) => void
/** The tab's stream (StreamProvider): follow topics, hear events. */
export type Stream = { follow: (topics: string[]) => () => void; on: (name: StreamEventName, listener: StreamListener) => () => void }

export const StreamContext = createContext<Stream | null>(null)

/** Follows `topics` on the tab's stream while the component is mounted (nothing outside a StreamProvider). */
export function useStreamTopics(topics: string[]) {
  const stream = useContext(StreamContext)
  const key = [...new Set(topics)].sort().join(',')
  useEffect(() => (stream && key ? stream.follow(key.split(',')) : undefined), [stream, key])
}

/** Calls `listener` with each `name` event's data while the component is mounted. */
export function useStreamEvent<T>(name: StreamEventName, listener: (data: T) => void) {
  const stream = useContext(StreamContext)
  const latest = useRef(listener)
  useEffect(() => {
    latest.current = listener
  })
  useEffect(() => stream?.on(name, (data) => latest.current(data as T)), [stream, name])
}
