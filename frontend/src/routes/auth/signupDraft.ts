import { useState } from 'react'

/** What the three sign-up steps collect. The password is never written to storage. */
export type SignupDraft = {
  mobile: string
  email: string
  firstName: string
  lastName: string
  day: string
  month: string
  year: string
  governorate: string
  counterId: string
  address: string
  marketing: boolean
}

const KEY = 'signup-draft'
const empty: SignupDraft = { mobile: '', email: '', firstName: '', lastName: '', day: '', month: '', year: '', governorate: '', counterId: '', address: '', marketing: false }
// Kept in memory only, so Back keeps them during the visit but they never land in sessionStorage: the password, and
// the token that proves the mobile (30 minutes).
let password = ''
let token = ''

function read(): SignupDraft {
  try {
    return { ...empty, ...(JSON.parse(sessionStorage.getItem(KEY) ?? '{}') as Partial<SignupDraft>) }
  } catch {
    return empty
  }
}

/** The sign-up entries so far, kept across the steps (and a reload) in sessionStorage until the account is created. */
export function useSignupDraft() {
  const [draft, setDraft] = useState(read)
  const [secret, setSecret] = useState(password)
  const [proof, setProof] = useState(token)
  return {
    draft,
    password: secret,
    verificationToken: proof,
    update: (change: Partial<SignupDraft>) => {
      const next = { ...draft, ...change }
      setDraft(next)
      try {
        sessionStorage.setItem(KEY, JSON.stringify(next))
      } catch {
        // Storage blocked: the steps still work, but a reload starts over.
      }
    },
    setPassword: (value: string) => {
      password = value
      setSecret(value)
    },
    setVerificationToken: (value: string) => {
      token = value
      setProof(value)
    },
    clear: () => {
      password = ''
      token = ''
      try {
        sessionStorage.removeItem(KEY)
      } catch {
        // Nothing stored.
      }
    },
  }
}

/** 0–4: long enough, mixed case, a number, a symbol. */
export const passwordStrength = (value: string) => [value.length >= 8, /[a-z]/.test(value) && /[A-Z]/.test(value), /\d/.test(value), /[^A-Za-z0-9]/.test(value)].filter(Boolean).length

export const isEmail = (value: string) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value.trim())
