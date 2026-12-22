ARG VERSION=1.4.1

FROM --platform=$BUILDPLATFORM node:26-alpine AS webui-builder
ARG VERSION
ENV VITE_APP_VERSION=${VERSION}
WORKDIR /app
COPY ui/package.json ui/package-lock.json ./ui/
RUN cd ui && npm ci
COPY ui ./ui
RUN cd ui && npm run build

FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine AS server-builder
ARG TARGETOS
ARG TARGETARCH
ARG VERSION
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata
COPY . /app/
RUN rm -rf /app/ui/dist /app/ui/node_modules
COPY --from=webui-builder /app/ui/dist /app/ui/dist
ENV CGO_ENABLED=0
RUN version="${VERSION#v}" && GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" go build -trimpath -ldflags="-s -w -X qingyu-certdns/internal/app.AppVersion=${version}" -o /qingyu-certdns .

FROM alpine:3.22
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata && \
  adduser -D -H -u 10001 certdns && \
  mkdir -p /app/pb_data /app/licenses && \
  chown -R certdns:certdns /app
COPY --from=server-builder /qingyu-certdns /app/qingyu-certdns
COPY --from=server-builder /app/LICENSE /app/licenses/LICENSE
COPY --from=server-builder /app/THIRD_PARTY_LICENSES.md /app/licenses/THIRD_PARTY_LICENSES.md
USER certdns
EXPOSE 8090
ENTRYPOINT ["/app/qingyu-certdns", "serve", "--http", "0.0.0.0:8090"]
