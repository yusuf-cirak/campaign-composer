FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/...

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H app && install -d -o app -g app /runs
COPY --from=build /out/ /usr/local/bin/
USER app
HEALTHCHECK --interval=2s --timeout=3s --retries=30 CMD wget -qO- http://127.0.0.1:9090/readyz
