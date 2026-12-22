FROM golang:1.24-alpine AS build
RUN apk add --no-cache bash git
WORKDIR /src
COPY . .
RUN if grep -q "celestix/gotgproto" go.mod && [ -s go.sum ]; then go mod download; else bash scripts/pin-td.sh; fi
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/KuttuBot-Go .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata mediainfo
WORKDIR /app
COPY --from=build /out/KuttuBot-Go /app/KuttuBot-Go
COPY site /app/site
COPY miniapp /app/miniapp
EXPOSE 8080
CMD ["/app/KuttuBot-Go"]
