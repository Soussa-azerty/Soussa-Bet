import type { en } from '../en'
import { account } from './account'
import { admin } from './admin'
import { auth } from './auth'
import { backOffice } from './backOffice'
import { common } from './common'
import { owner } from './owner'
import { player } from './player'
import { superAdmin } from './superAdmin'

export const fr: typeof en = { common, auth, backOffice, owner, superAdmin, admin, player, account }
