# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/vogelhausd .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/vogelhausd /vogelhausd
USER 65532:65532
VOLUME ["/data"]
EXPOSE 8090
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/vogelhausd", "--healthcheck"]
ENTRYPOINT ["/vogelhausd"]
