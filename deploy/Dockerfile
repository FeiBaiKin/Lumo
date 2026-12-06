# syntax=docker/dockerfile:1
#
# Lumo 生产镜像：从源码构建，产出服务端二进制 + 外置静态资产（web / themes / plugins）+ distroless 运行层。
#
#   docker build -f deploy/Dockerfile -t lumo:local .

# ---------- 阶段 1：前端构建 ----------
FROM --platform=$BUILDPLATFORM node:24-alpine AS web

WORKDIR /src/web

COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build

# ---------- 阶段 2：Go 二进制 ----------
FROM --platform=$BUILDPLATFORM golang:1.26.4-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=0.0.0-dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown

ARG TARGETOS
ARG TARGETARCH

RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} \
    go build \
      -tags nodynamic \
      -trimpath \
      -ldflags="-s -w \
        -X github.com/FeiBaiKin/lumo/internal/version.Version=${VERSION} \
        -X github.com/FeiBaiKin/lumo/internal/version.Commit=${COMMIT} \
        -X github.com/FeiBaiKin/lumo/internal/version.Date=${BUILD_DATE}" \
      -o /out/lumo ./cmd/lumo

RUN mkdir -p /out/data /out/plugins

# ---------- 阶段 3：运行 ----------
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/lumo /lumo
COPY --from=web /src/web/dist /web/dist
COPY --chown=nonroot:nonroot themes/ink /themes/ink
COPY --from=build --chown=nonroot:nonroot /out/plugins /plugins
COPY --from=build --chown=nonroot:nonroot /out/data /data

WORKDIR /
ENV LUMO_WEB_DIR=/web/dist \
    LUMO_THEMES_DIR=/themes \
    LUMO_PLUGINS_DIR=/plugins \
    LUMO_DATA_DIR=/data

EXPOSE 8080

USER nonroot:nonroot

ENTRYPOINT ["/lumo"]
CMD ["serve"]
