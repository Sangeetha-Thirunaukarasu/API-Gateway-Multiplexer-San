# Stage 1: Securely compile the source code bundle inside Golang Linux environment
FROM golang:1.26-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Turn off CGO to build a fully static binary with zero external OS dependencies
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o server .

# Stage 2: Distribute using an empty Scratch baseline image (0 MB overhead)
FROM scratch
WORKDIR /
COPY --from=builder /app/server /server
EXPOSE 8080
ENTRYPOINT ["/server"]
