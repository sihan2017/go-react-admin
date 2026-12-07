FROM public.ecr.aws/docker/library/node:22-alpine AS builder
RUN corepack enable && corepack prepare pnpm@12.23.0 --activate
WORKDIR /app
COPY web/admin/package.json web/admin/pnpm-lock.yaml web/admin/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/admin/ .
RUN pnpm build

FROM public.ecr.aws/docker/library/nginx:1.27-alpine
COPY deploy/nginx/default.conf /etc/nginx/conf.d/default.conf
COPY --from=builder /app/dist /usr/share/nginx/html
EXPOSE 80
