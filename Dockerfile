# ==========================================
# ЭТАП 1: Сборка Go-бинарника
# ==========================================
FROM golang:1.23-alpine AS builder

# Устанавливаем рабочую директорию
WORKDIR /app

# Устанавливаем git (нужен для скачивания некоторых зависимостей)
RUN apk add --no-cache git

# Копируем файлы модулей и скачиваем зависимости (для кеширования слоев)
COPY go.mod go.sum ./
RUN go mod download

# Копируем весь исходный код
COPY . .

# Собираем статический бинарник (CGO_ENABLED=0 делает его независимым от libc)
# Указываем точку входа ./cmd/bot
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /bot ./cmd/bot

# ==========================================
# ЭТАП 2: Финальный образ с Chromium
# ==========================================
# Используем официальный образ с headless Chromium для chromedp
FROM chromedp/headless-shell:latest

# Устанавливаем CA-сертификаты (для HTTPS) и шрифты DejaVu (для кириллицы на графиках)
RUN apt-get update && apt-get install -y \
    ca-certificates \
    fonts-dejavu-core \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

# Копируем скомпилированный бинарник из первого этапа
COPY --from=builder /bot /app/bot

# Указываем chromedp, где искать исполняемый файл браузера
ENV CHROME_PATH=/headless-shell/headless-shell

# Порт для Health Check (который мы добавили в main.go)
ENV PORT=8080
EXPOSE 8080

# Запускаем бота
CMD ["/app/bot"]