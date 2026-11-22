FROM golang:1.27.3-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /api ./cmd/api && CGO_ENABLED=0 go build -trimpath -o /migrate ./cmd/migrate && CGO_ENABLED=0 go build -trimpath -o /storage-init ./cmd/storage-init && CGO_ENABLED=0 go build -trimpath -o /evidence-cleanup ./cmd/evidence-cleanup
FROM alpine:3.22
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 app
COPY --from=build /api /migrate /storage-init /evidence-cleanup /
USER app
EXPOSE 8080
CMD ["/api"]
