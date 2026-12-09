# Dokime — atajos de desarrollo
#
# Requiere GNU Make en Windows: `scoop install make` o `choco install make`
# Todo comando laravel corre DENTRO del contenedor via docker compose exec.
# Para pasar argumentos: make make:migration args="create_posts_table"

DC   := docker compose
EXEC := $(DC) exec app
LV   := $(EXEC) laravel

args :=

# ---------- Ciclo de vida del entorno ----------

.PHONY: up down restart build logs bash ps
up: ## Levanta el entorno (la app se sirve sola en :8080)
	$(DC) up -d

down: ## Apaga el entorno
	$(DC) down

stop: ## Pausa el entorno
	$(DC) stop

restart: ## Reinicia el contenedor (y con ello laravel dev)
	$(DC) restart app

build: ## Reconstruye la imagen del contenedor
	$(DC) build

logs: ## Output en vivo de laravel dev (server + queue + vite)
	$(DC) logs -f app

bash: ## Shell dentro del contenedor
	$(EXEC) bash

ps: ## Estado de los contenedores
	$(DC) ps

# ---------- Verificación ----------

.PHONY: test vet fmt types check check-fix verify
test: ## go test ./... (usa args="-run Posts ./tests/feature" para filtrar)
	$(EXEC) go test $(args) ./...

vet: ## go vet
	$(EXEC) go vet ./...

fmt: ## gofmt -w .
	$(EXEC) gofmt -w .

types: ## Typecheck del frontend
	$(EXEC) npm run types:check

check: ## Lint/format del frontend
	$(EXEC) npm run check

check-fix: ## Lint/format del frontend con autofix
	$(EXEC) npm run check:fix

verify: test vet types check ## Corre toda la verificación antes de un PR

# ---------- Laravel: aplicación ----------

.PHONY: inspire list serve migrate app-up app-down
inspire: ## Quote inspiracional
	$(LV) inspire $(args)

list: ## Lista los comandos disponibles
	$(LV) list $(args)

serve: ## Sirve la app sin watcher (normalmente no lo necesitas: laravel dev ya corre)
	$(LV) serve $(args)

migrate: ## Corre las migraciones pendientes
	$(LV) migrate $(args)

app-up: ## Saca la app de modo mantenimiento
	$(LV) up $(args)

app-down: ## Pone la app en modo mantenimiento
	$(LV) down $(args)

# ---------- Laravel: cache ----------

.PHONY: cache\:clear cache\:prune
cache\:clear: ## Limpia el caché de la aplicación
	$(LV) cache:clear $(args)

cache\:prune: ## Poda entradas expiradas del caché
	$(LV) cache:prune $(args)

# ---------- Laravel: base de datos ----------

.PHONY: db\:seed migrate\:fresh migrate\:status schema\:dump
db\:seed: ## Corre los seeders
	$(LV) db:seed $(args)

migrate\:fresh: ## Drop de todas las tablas y corre todas las migraciones (cuidado: destructivo)
	$(LV) migrate:fresh $(args)

migrate\:status: ## Lista migraciones y su estado
	$(LV) migrate:status $(args)

schema\:dump: ## Vuelca el schema de la BD a un archivo
	$(LV) schema:dump $(args)

# ---------- Laravel: feature flags ----------

.PHONY: feature\:purge
feature\:purge: ## Borra los valores de features almacenados
	$(LV) feature:purge $(args)

# ---------- Laravel: key ----------

.PHONY: key\:generate
key\:generate: ## Genera una APP_KEY nueva
	$(LV) key:generate $(args)

# ---------- Laravel: generadores ----------

.PHONY: make\:command make\:job make\:migration
make\:command: ## Crea un comando (args="SendEmails")
	$(LV) make:command $(args)

make\:job: ## Crea un queued job (args="ProcessPodcast")
	$(LV) make:job $(args)

make\:migration: ## Crea una migración (args="create_posts_table")
	$(LV) make:migration $(args)

# ---------- Laravel: colas ----------

.PHONY: queue\:clear queue\:continue queue\:failed queue\:flush queue\:forget queue\:pause queue\:prune-batches queue\:restart queue\:retry queue\:retry-batch queue\:work
queue\:clear: ## Borra todos los jobs de una cola
	$(LV) queue:clear $(args)

queue\:continue: ## Reanuda una cola pausada
	$(LV) queue:continue $(args)

queue\:failed: ## Lista los jobs fallidos
	$(LV) queue:failed $(args)

queue\:flush: ## Borra los jobs fallidos
	$(LV) queue:flush $(args)

queue\:forget: ## Borra un job fallido (args="<id>")
	$(LV) queue:forget $(args)

queue\:pause: ## Pausa una cola
	$(LV) queue:pause $(args)

queue\:prune-batches: ## Borra batches viejos
	$(LV) queue:prune-batches $(args)

queue\:restart: ## Reinicia los queue workers
	$(LV) queue:restart $(args)

queue\:retry: ## Reintenta jobs fallidos
	$(LV) queue:retry $(args)

queue\:retry-batch: ## Reintenta los jobs fallidos de batches
	$(LV) queue:retry-batch $(args)

queue\:work: ## Procesa jobs (normalmente no lo necesitas: laravel dev ya corre uno)
	$(LV) queue:work $(args)

# ---------- Laravel: reverb / websockets ----------

.PHONY: reverb\:start
reverb\:start: ## Arranca el servidor Reverb (websockets)
	$(LV) reverb:start $(args)

# ---------- Laravel: rutas ----------

.PHONY: route\:list
route\:list: ## Lista las rutas registradas
	$(LV) route:list $(args)

# ---------- Laravel: scheduler ----------

.PHONY: schedule\:clear-cache schedule\:interrupt schedule\:list schedule\:run schedule\:work
schedule\:clear-cache: ## Limpia los locks de overlap de tareas programadas
	$(LV) schedule:clear-cache $(args)

schedule\:interrupt: ## Interrumpe la corrida actual del scheduler
	$(LV) schedule:interrupt $(args)

schedule\:list: ## Lista las tareas programadas
	$(LV) schedule:list $(args)

schedule\:run: ## Corre las tareas programadas pendientes
	$(LV) schedule:run $(args)

schedule\:work: ## Corre el scheduler cada minuto
	$(LV) schedule:work $(args)

# ---------- Laravel: búsqueda ----------

.PHONY: search\:delete-index search\:flush search\:import search\:index
search\:delete-index: ## Borra un índice de búsqueda
	$(LV) search:delete-index $(args)

search\:flush: ## Vacía el índice de búsqueda de un modelo
	$(LV) search:flush $(args)

search\:import: ## Importa las filas de un modelo a su índice
	$(LV) search:import $(args)

search\:index: ## Crea los índices de los modelos searchable
	$(LV) search:index $(args)

# ---------- Laravel: vendor ----------

.PHONY: vendor\:publish
vendor\:publish: ## Publica vistas de Laravel o paquetes
	$(LV) vendor:publish $(args)

# ---------- Laravel: workflows ----------

.PHONY: workflow\:cancel workflow\:list workflow\:prune workflow\:recover workflow\:retry workflow\:show
workflow\:cancel: ## Cancela runs de workflow (args="<id>")
	$(LV) workflow:cancel $(args)

workflow\:list: ## Lista los runs de workflow
	$(LV) workflow:list $(args)

workflow\:prune: ## Borra runs de workflow viejos
	$(LV) workflow:prune $(args)

workflow\:recover: ## Despierta runs de workflow vencidos
	$(LV) workflow:recover $(args)

workflow\:retry: ## Continúa runs fallidos desde el paso que falló
	$(LV) workflow:retry $(args)

workflow\:show: ## Muestra un run con sus pasos (args="<id>")
	$(LV) workflow:show $(args)

# ---------- Ayuda ----------

.PHONY: help
help: ## Muestra esta ayuda
	@grep -E '^[a-zA-Z0-9_\\:-]+:.*## ' $(MAKEFILE_LIST) | \
		sed -E 's/^([^ ]*):[^#]*## (.*)/\1@@\2/' | \
		sed 's/\\:/:/g' | \
		awk -F'@@' '{printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}'

.DEFAULT_GOAL := help
