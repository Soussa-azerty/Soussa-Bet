import { defineConfig, triggers } from 'cf/config'

// The SPA on Workers Static Assets (plan Task 2.3), one Worker per environment:
//   DOMAIN=example.tn npx cf deploy --mode staging   (or --mode production)
// The Worker takes every path of the player and office hosts; Terraform adds `/api/*` routes with no Worker
// (deploy/terraform/cloudflare/tunnel.tf), which win as the more specific pattern and reach the Go origin via the Tunnel.
// vite.config.ts loads this file for every build, dev run and test, so DOMAIN is only read here: without it (or while
// it's the [DOMAIN] placeholder, O18) the Worker gets no routes, and with workersDev and previewUrls off it's reachable nowhere.
export default defineConfig(({ mode }) => {
  const domain = process.env.DOMAIN?.includes('[') ? undefined : process.env.DOMAIN
  const prod = mode === 'production'
  const hosts = prod ? [`${domain}`, `office.${domain}`] : [`${mode}.${domain}`, `office-${mode}.${domain}`]
  return {
    worker: {
      name: prod ? 'spa-prod' : `spa-${mode}`,
      compatibilityDate: '2026-10-23',
      assets: { notFoundHandling: 'single-page-application' },
      workersDev: false,
      previewUrls: false,
      triggers: domain ? hosts.map((host) => triggers.fetch({ pattern: `${host}/*`, zone: domain })) : [],
    },
  }
})
