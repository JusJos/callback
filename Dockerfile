# Callback in one small image: the web app is built, then embedded in a single Go binary.
#   docker build -t callback .
#   docker run -p 8080:8080 -v callback:/data callback
# On a small server, deploy/update.sh builds the binary on your computer instead and ships only that.

FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
COPY collector/ /src/collector/
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
COPY --from=web /src/server/internal/web/dist/ ./internal/web/dist/
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/callback ./cmd/callback && mkdir /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build --chown=nonroot:nonroot /out/ /
ENV CALLBACK_DATA=/data CALLBACK_ADDR=:8080
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/callback", "health"]
ENTRYPOINT ["/callback"]
