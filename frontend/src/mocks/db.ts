import type { DeviceConflict, Role, Session } from '@/features/auth/api'

type MockAccount = Session & {
  mobile: string
  /** Demo only: the real API stores passwords hashed and never returns them. */
  password: string
  /** Set when the account is already live on another device, so a sign-in here is refused. */
  signedInElsewhere?: DeviceConflict['activeDevice']
}

const account = (accountId: string, role: Role, name: string, parentName: string | null, mobile: string, password: string): MockAccount => ({
  accountId,
  role,
  name,
  parentName,
  mobile,
  password,
})

// Sample people from the designs. Log in with the mobile (8 digits) and password listed in README.md.
export const accounts: MockAccount[] = [
  account('OWNER', 'owner', 'Owner account', null, '+21650000001', 'owner-demo'),
  account('SA-01', 'super_admin', 'SA-01 · Tunis North', 'the owner', '+21650000002', 'super-demo'),
  account('AD-0142', 'admin', '0142 · Ariana Soghra', 'SA-01 · Tunis North', '+21650000003', 'admin-demo'),
  {
    ...account('PL-1001', 'player', 'Yassine Mansouri', '0142 · Ariana Soghra', '+21620123456', 'password12'),
    signedInElsewhere: { kind: 'phone', label: 'iPhone · App', ip: '102.157.•••.9', place: 'Tunis', since: '2026-10-17T16:55:00Z' },
  },
  account('PL-1002', 'player', 'Amira Ben Salah', '0142 · Ariana Soghra', '+21622123456', 'player-demo'),
]

/** What the real API would derive from this request's user agent and IP. */
export const thisDevice = { kind: 'desktop', label: 'Windows PC', ip: '41.226.•••.77' } as const

export const toSession = ({ accountId, role, name, parentName }: MockAccount): Session => ({ accountId, role, name, parentName })
