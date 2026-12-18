ARG NODE_IMAGE=node:26.15.1-bookworm-slim
FROM --platform=$BUILDPLATFORM ${NODE_IMAGE} AS builder
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
COPY package*.json ./
RUN npm ci --no-audit --no-fund
COPY . .
RUN npm run build

FROM --platform=$BUILDPLATFORM ${NODE_IMAGE} AS production-deps
WORKDIR /app
COPY package*.json ./
ARG TARGETARCH
# Select native optional packages without running Node under QEMU.
RUN case "$TARGETARCH" in amd64) cpu=x64;; arm64) cpu=arm64;; *) exit 1;; esac && \
    npm ci --cpu="$cpu" --ignore-scripts --omit=dev --no-audit --no-fund

FROM ${NODE_IMAGE}
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=8080 HOST=0.0.0.0
COPY package*.json ./
COPY --from=production-deps /app/node_modules ./node_modules
COPY --from=builder /app/server.mjs /app/next.config.ts ./
COPY --from=builder --chown=node:node /app/.next ./.next
USER node
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=30s CMD node -e "fetch('http://127.0.0.1:'+process.env.PORT+'/login').then(r=>process.exit(r.ok?0:1))"
CMD ["node", "server.mjs"]
