IMG ?= ghcr.io/openclaw/lobster-operator:latest

.PHONY: build run crd-install docker-build deploy sample-apply fmt vet

build: fmt vet
	go build -o bin/manager main.go

run: fmt vet
	SKILL_HUB_URL=http://host.docker.internal:8001 go run main.go

fmt:
	go fmt ./...

vet:
	go vet ./...

crd-install:
	kubectl apply -f manifests/crd.yaml

rbac-install:
	kubectl apply -f manifests/rbac.yaml

docker-build:
	docker build -t $(IMG) .

deploy: crd-install rbac-install
	kubectl apply -f manifests/deployment.yaml

sample-apply:
	kubectl apply -f manifests/samples/

undeploy:
	kubectl delete -f manifests/deployment.yaml || true
	kubectl delete -f manifests/rbac.yaml || true
	kubectl delete -f manifests/crd.yaml || true
