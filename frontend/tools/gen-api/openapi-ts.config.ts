import { defineConfig } from '@hey-api/openapi-ts'

// Zod 4 schemas from the backend contract. Run `npm run gen:api` (from frontend/) after a contract change.
export default defineConfig({
  input: '../../../backend/api/openapi.yaml',
  output: '../../src/shared/api/generated',
  plugins: ['zod'],
})
