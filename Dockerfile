FROM golang:1.22-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY main.go .
RUN CGO_ENABLED=0 go build -o vw-sidecar .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=build /app/vw-sidecar /usr/local/bin/vw-sidecar
USER 1000:1000
ENTRYPOINT ["vw-sidecar"]
