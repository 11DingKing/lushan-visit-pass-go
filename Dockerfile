FROM golang:1.25-bookworm AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/lushan-pass ./cmd/server && mkdir -p /out/data

FROM gcr.io/distroless/base-debian12:nonroot
WORKDIR /app
COPY --from=build /out/lushan-pass /app/lushan-pass
COPY --from=build --chown=65532:65532 /out/data /data
ENV LUSHAN_HTTP_ADDR=:8080 LUSHAN_DATABASE_PATH=/data/lushan.db LUSHAN_TIMEZONE=Asia/Shanghai
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/app/lushan-pass"]
