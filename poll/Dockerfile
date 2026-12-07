# --- Stufe 1: Build-Umgebung ---
# Go-Version muss zur go-Direktive in go.mod passen (go 1.27.4)
FROM golang:1.27-alpine AS builder

# Arbeitsverzeichnis im Container setzen
WORKDIR /app

# Zuerst nur go.mod und go.sum kopieren (nutzt den Docker-Build-Cache)
COPY go.mod go.sum ./
RUN go mod download

# Restlichen Quellcode kopieren
COPY . .

# Statische Binary kompilieren (CGO_ENABLED=0 verhindert Abhängigkeiten zu C-Bibliotheken)
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/server .

# --- Stufe 2: Minimale Laufzeit-Umgebung ---
FROM alpine:3.23

# Nicht-Root-Benutzer aus Sicherheitsgründen anlegen
RUN adduser -D -g '' appuser
USER appuser

WORKDIR /app

# Nur die fertige Binary aus Stufe 1 herüberkopieren
COPY --from=builder /app/server .

# Standard-Port; MONGO_URI, INTERNAL_SECRET, INTERNAL_SECRET_HEADER und
# INTERNAL_URL müssen beim Start per -e / --env-file gesetzt werden
ENV PORT=5081

# Dokumentieren, auf welchem Port die App läuft
EXPOSE $PORT

# Binary beim Container-Start ausführen
CMD ["./server"]
