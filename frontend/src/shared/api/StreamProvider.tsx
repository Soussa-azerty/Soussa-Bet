import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { API_BASE } from './client'
import { StreamContext, streamEventNames, type Stream, type StreamEventName, type StreamListener } from './useStream'

// Topics asked for together (a page's rows mounting) open one stream, not one each.
const SETTLE_MS = 300
const MAX_TOPICS = 50 // the server's limit

/**
 * One server-sent event stream per tab (the server allows 3 per session) for every topic the page's components follow.
 * It reopens when the topics change. After a drop it reconnects, backing off while the server refuses, and each reopen
 * after the first reloads what the page shows: events sent meanwhile are lost.
 */
export function StreamProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const listeners = useRef(new Map<StreamEventName, Set<StreamListener>>())
  const [topics, setTopics] = useState('')
  const [stream] = useState<Stream>(() => {
    const counts = new Map<string, number>()
    let timer: ReturnType<typeof setTimeout> | undefined
    const changed = () => {
      clearTimeout(timer)
      timer = setTimeout(() => setTopics([...counts.keys()].sort().slice(0, MAX_TOPICS).join(',')), SETTLE_MS)
    }
    return {
      follow: (list) => {
        for (const topic of list) counts.set(topic, (counts.get(topic) ?? 0) + 1)
        changed()
        return () => {
          for (const topic of list) {
            const n = (counts.get(topic) ?? 1) - 1
            if (n > 0) counts.set(topic, n)
            else counts.delete(topic)
          }
          changed()
        }
      },
      on: (name, listener) => {
        const set = listeners.current.get(name) ?? new Set()
        listeners.current.set(name, set)
        set.add(listener)
        return () => set.delete(listener)
      },
    }
  })

  useEffect(() => {
    if (!topics || typeof EventSource === 'undefined') return
    let source: EventSource | undefined
    let retry: ReturnType<typeof setTimeout> | undefined
    let wait = 1000
    let opened = false
    let stopped = false
    const connect = () => {
      const s = new EventSource(`${API_BASE}/stream?topics=${topics}`)
      source = s
      s.onopen = () => {
        wait = 1000
        if (opened) void queryClient.invalidateQueries()
        opened = true
      }
      // The browser reconnects a stream that ended by itself; one the server refused, or gave up on, stays closed.
      s.onerror = () => {
        if (s.readyState !== EventSource.CLOSED || stopped) return
        retry = setTimeout(connect, wait)
        wait = Math.min(wait * 2, 30_000)
      }
      for (const name of streamEventNames)
        s.addEventListener(name, (event) => {
          const data: unknown = JSON.parse((event as MessageEvent<string>).data)
          for (const listener of listeners.current.get(name) ?? []) listener(data)
        })
    }
    connect()
    return () => {
      stopped = true
      clearTimeout(retry)
      source?.close()
    }
  }, [topics, queryClient])

  return <StreamContext value={stream}>{children}</StreamContext>
}
