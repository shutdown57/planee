FROM node:26.15.1-trixie-slim AS build
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/nuxt.config.ts web/tsconfig.json web/components.json ./
COPY web/app ./app
COPY web/i18n ./i18n
COPY web/help ./help
COPY skills/planee/SKILL.md /src/skills/planee/SKILL.md
COPY api/openapi.json /src/api/openapi.json
RUN npm run generate

FROM caddy:2.11.9-alpine
COPY deployments/Caddyfile /etc/caddy/Caddyfile
COPY --from=build /src/web/.output/public/ /srv/
COPY --from=build /src/web/.output/private-help/ /opt/planee/private/_planee/help/
EXPOSE 8080
