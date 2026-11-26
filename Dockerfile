FROM golang:1.26.3-bookworm AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -o /authlog .

FROM ghcr.io/pressly/goose:v3.30.1
WORKDIR /app
COPY --from=build /authlog /app/authlog
COPY migrations ./migrations
EXPOSE 8080
ENTRYPOINT ["/app/authlog"]
