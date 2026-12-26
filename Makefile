.DEFAULT_GOAL := help

# Each local port is PORT_BASE plus its usual port; without a base, the usual ports.
PORT_BASE     ?= 0
PORT          ?= $(shell echo $$(( $(PORT_BASE) + 8080 )))
EMULATOR_PORT ?= $(shell echo $$(( $(PORT_BASE) + 8081 )))
VITE_PORT     ?= $(shell echo $$(( $(PORT_BASE) + 5173 )))

FIRESTORE_EMULATOR_HOST := 127.0.0.1:$(EMULATOR_PORT)
# Public identifier of the Spotify app; its secret is in fnox.toml.
SPOTIFY_CLIENT_ID ?= d5b815f875cc406aa3b06c2ea58335e9

PROJECT    := sebastienfr-playlist
REGION     := europe-west1
SERVICE    := playlist
IMAGE      := $(REGION)-docker.pkg.dev/$(PROJECT)/$(SERVICE)/server
VERSION    ?= $(shell git rev-parse --short HEAD)
PUBLIC_ORIGIN := https://playlist.sebastienfr.fr
CANDIDATE     := candidate
CONFIRM_VALUE := yes
GCLOUD_TARGET := --project $(PROJECT) --region $(REGION)
RUN_DESCRIBE  := gcloud run services describe $(SERVICE) $(GCLOUD_TARGET)
CURL_CHECK    := -fsS -o /dev/null --max-time 20 --retry 5 --retry-delay 3 --retry-all-errors
GOVULNCHECK   := golang.org/x/vuln/cmd/govulncheck@v1.11.0
LAN_IP      = $(shell ipconfig getifaddr $$(route -n get default 2>/dev/null | awk '/interface:/{print $$2}'))
DEV_ENV    := ENV=dev PHOTO_DIR=var/photos FIRESTORE_EMULATOR_HOST=$(FIRESTORE_EMULATOR_HOST)
TF         := terraform -chdir=infra/terraform

export PORT EMULATOR_PORT VITE_PORT SPOTIFY_CLIENT_ID

.PHONY: help build build/web lint vuln test test/web test/spotify test/lyrics docker/dev/up docker/dev/down run/dev run/lan \
	run/web admin/create admin/password docker/build infra/validate release/image release/candidate release/promote deploy

help:
	@echo "Local game"
	@echo "  make admin/create LOGIN=x   - Create a local host account (asks for the password)"
	@echo "  make admin/password LOGIN=x - Change its password"
	@echo "  make run/dev                - Play on this Mac: http://127.0.0.1:$(PORT)/hote"
	@echo "  make run/lan                - Same, and phones on the home network can join"
	@echo "  make run/web                - Vite with hot reload on port $(VITE_PORT), beside run/dev"
	@echo "  make docker/dev/up | down   - Start or stop the Firestore emulator (down erases its data)"
	@echo "Checks"
	@echo "  make lint                   - Go and TypeScript"
	@echo "  make test                   - Go tests, against the emulator"
	@echo "  make test/web               - Web tests"
	@echo "  make vuln                   - Known flaws in the Go and web dependencies"
	@echo "  make test/spotify           - Search and lookup on the real Spotify"
	@echo "Delivery"
	@echo "  make docker/build           - Build the production image"
	@echo "  make infra/validate         - Check the Terraform files, without applying anything"
	@echo "  make deploy CONFIRM=yes     - Build and release by hand; a version tag does it from GitHub"

web/node_modules: web/package.json web/package-lock.json
	cd web && npm ci --no-audit --no-fund
	@touch $@

build/web: web/node_modules
	cd web && npm run build

build: build/web
	go build -trimpath -o bin/server ./cmd/server

lint: web/node_modules
	@test -z "$$(gofmt -l cmd internal web/embed.go)" || { gofmt -l cmd internal web/embed.go; exit 1; }
	golangci-lint run ./...
	cd web && npm run lint

vuln:
	go run $(GOVULNCHECK) ./...
	cd web && npm audit --omit=dev

test: docker/dev/up
	FIRESTORE_EMULATOR_HOST=$(FIRESTORE_EMULATOR_HOST) go test ./...

test/web: web/node_modules
	cd web && npm test

test/spotify:
	SPOTIFY_LIVE=1 fnox exec -- go test -count=1 -run TestLive -v ./internal/spotify

test/lyrics:
	LYRICS_LIVE=1 go test -count=1 -run TestLive -v ./internal/lyrics

docker/dev/up:
	@docker compose up -d firestore
	@until curl -s -o /dev/null http://$(FIRESTORE_EMULATOR_HOST); do sleep 0.5; done

docker/dev/down:
	docker compose down

run/dev: docker/dev/up build
	$(DEV_ENV) fnox exec -- bin/server

run/lan: docker/dev/up build
	@echo "Listening on the whole home network; phones join through http://$(LAN_IP):$(PORT)"
	$(DEV_ENV) LISTEN_HOST=0.0.0.0 JOIN_ORIGIN=http://$(LAN_IP):$(PORT) fnox exec -- bin/server

run/web: web/node_modules
	cd web && npm run dev

admin/create: docker/dev/up
	@FIRESTORE_EMULATOR_HOST=$(FIRESTORE_EMULATOR_HOST) go run ./cmd/playlist-admin create-host --login "$(LOGIN)"

admin/password: docker/dev/up
	@FIRESTORE_EMULATOR_HOST=$(FIRESTORE_EMULATOR_HOST) go run ./cmd/playlist-admin set-password --login "$(LOGIN)"

docker/build:
	docker build --platform linux/amd64 -t $(SERVICE):$(VERSION) .

infra/validate:
	terraform fmt -check -recursive infra/terraform
	$(TF) init -backend=false -input=false >/dev/null
	$(TF) validate

# The release workflow runs these three in order. The new revision gets no visitor until it answers,
# and loses them if the site then does not.
release/image: docker/build
	gcloud auth configure-docker $(REGION)-docker.pkg.dev --quiet
	docker tag $(SERVICE):$(VERSION) $(IMAGE):$(VERSION)
	docker push $(IMAGE):$(VERSION)

release/candidate:
	gcloud run deploy $(SERVICE) $(GCLOUD_TARGET) --image $(IMAGE):$(VERSION) --no-traffic --tag $(CANDIDATE)
	@url=$$($(RUN_DESCRIBE) --format=json | jq -r '.status.traffic[] | select(.tag == "$(CANDIDATE)") | .url') && \
	curl $(CURL_CHECK) "$$url/" || { echo "The new revision does not answer"; exit 1; }

release/promote:
	@previous=$$($(RUN_DESCRIBE) --format=json | jq -r '[.status.traffic[] | select(.percent == 100) | .revisionName][0]') && \
	gcloud run services update-traffic $(SERVICE) $(GCLOUD_TARGET) --to-latest --remove-tags $(CANDIDATE) && \
	{ curl $(CURL_CHECK) "$(PUBLIC_ORIGIN)/" || { \
		echo "The site does not answer, going back to $$previous"; \
		gcloud run services update-traffic $(SERVICE) $(GCLOUD_TARGET) --to-revisions "$$previous=100"; exit 1; }; }

deploy:
	@test -z "$$(git status --porcelain)" || { echo "Commit first: the image is named after the commit."; exit 1; }
	@echo "Releasing $(VERSION) to $(PROJECT) as $$(gcloud config get-value account 2>/dev/null)"
	@[ "$(CONFIRM)" = "$(CONFIRM_VALUE)" ] || { echo "Re-run with CONFIRM=$(CONFIRM_VALUE) to proceed"; exit 1; }
	gcloud builds submit $(GCLOUD_TARGET) --config cloudbuild.yaml --substitutions _IMAGE=$(IMAGE):$(VERSION) .
	$(MAKE) release/candidate VERSION=$(VERSION)
	$(MAKE) release/promote
