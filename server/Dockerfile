FROM public.ecr.aws/docker/library/golang:1.27-alpine AS builder
WORKDIR /src
ENV GOPROXY=https://goproxy.cn,direct
COPY server/go.mod server/go.sum ./server/
WORKDIR /src/server
RUN go mod download
COPY server/ .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/fde-server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -o /out/fde-cli ./cmd/cli

FROM public.ecr.aws/docker/library/alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/fde-server /app/fde-server
COPY --from=builder /out/fde-cli /app/fde-cli
COPY server/configs/config.yaml /app/configs/config.yaml
EXPOSE 8080
ENTRYPOINT ["/app/fde-server", "-config", "/app/configs/config.yaml"]
