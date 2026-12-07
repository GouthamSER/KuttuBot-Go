FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download || true
COPY . .
RUN go get github.com/celestix/gotgproto@v1.0.0-beta22 && go mod tidy && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/KuttuBot-Go .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata mediainfo
WORKDIR /app
COPY --from=build /out/KuttuBot-Go /app/KuttuBot-Go
COPY site /app/site
COPY miniapp /app/miniapp
EXPOSE 8080
CMD ["/app/KuttuBot-Go"]
