# --- build stage ---
FROM golang:1.22-alpine AS build

WORKDIR /src

# Сначала качаем зависимости — слой кешируется, если go.mod/go.sum не менялись.
COPY go.mod go.sum* ./
RUN go mod download || true

COPY . .

# Статический бинарь — чтобы спокойно жил в distroless/alpine.
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/app .

# --- runtime stage ---
FROM alpine:3.20

RUN adduser -D -u 10001 app
USER app

COPY --from=build /out/app /app

EXPOSE 8080
ENTRYPOINT ["/app"]
