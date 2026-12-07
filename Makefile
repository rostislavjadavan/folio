APP ?= kibinotes
GO := mise exec -- go
NPM := mise exec -- npm

.PHONY: build frontend clean dev dev-frontend dev-backend test check air

build: frontend
	$(GO) build -o $(APP) ./cmd/kibinotes

frontend: web/node_modules
	cd web && $(NPM) run build

web/node_modules: web/package.json web/package-lock.json
	cd web && $(NPM) ci

air:
	@mkdir -p .bin
	@test -x ./.bin/air || mise exec -- env GOBIN=$$PWD/.bin go install github.com/air-verse/air@latest

dev: air web/node_modules
	@mkdir -p web/dist
	@touch web/dist/.gitkeep
	@echo "Starting the app at http://localhost:8080 (Go + Vite HMR)..."
	@trap 'kill 0' EXIT; \
		VITE_DEV_URL=http://localhost:5173 mise exec -- ./.bin/air & \
		cd web && $(NPM) run dev & \
		wait

dev-frontend: web/node_modules
	cd web && $(NPM) run dev

dev-backend: air
	@mkdir -p web/dist
	@touch web/dist/.gitkeep
	mise exec -- ./.bin/air

test:
	$(GO) test ./...

check: test frontend

clean:
	rm -f $(APP)
	rm -rf tmp web/dist/assets web/dist/index.html
	touch web/dist/.gitkeep
