FROM golang:1.27.4-alpine

WORKDIR /app

RUN apk add --no-cache \
    bash \
    build-base \
    ca-certificates \
    curl \
    git \
    nodejs \
    npm \
    sqlite \
    tar \
    xz

# Redirigir cachés de Go a rutas que serán persistidas vía volúmenes nombrados
ENV GOCACHE=/root/.cache/go-build
ENV GOMODCACHE=/root/.cache/go-mod
ENV PATH="/root/.laravel/bin:${PATH}"

RUN curl -fsSL https://laravel.com/install.sh | LARAVEL_CLI_NO_MODIFY_PATH=1 sh

# Instalar gopls (el motor de autocompletado, solo si se usa devcontainer)
RUN go install golang.org/x/tools/gopls@latest

CMD ["sleep", "infinity"]
