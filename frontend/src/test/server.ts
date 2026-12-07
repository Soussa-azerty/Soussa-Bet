import { setupServer } from 'msw/node'
import { handlers } from '@/mocks/handlers'

/** The same fake API the browser uses in dev, for tests. Override per test with `server.use(...)`. */
export const server = setupServer(...handlers)
