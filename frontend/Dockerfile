# The SPA for the local Docker stack only (deploy/compose/dev.yml, profile `stack`): staging and production serve it
# from Cloudflare Workers (cloudflare.config.ts). nginx serves the build and forwards /api to the api container.
# Node 22 on Debian like CI (.github/workflows/frontend.yml): the lockfile's native binaries are glibc ones.
FROM node:22.23.5-trixie-slim@sha256:f0960f8dc047f358e3fb428f36ccba21732194fa5f0cac849f401e63e62fb9e6 AS build
# The Cloudflare plugin starts workerd during the build, which won't start without the system CA store.
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:1.30.8-alpine-slim@sha256:e9eaa7298465eab06d618c51556fdcf3fb5061f9ff40bd28ee898fbd7ee7f900
COPY nginx.conf /etc/nginx/conf.d/default.conf
# The Cloudflare plugin writes the static assets here, not to dist/.
COPY --from=build /src/.cloudflare/output/v0/workers/default/assets /usr/share/nginx/html
