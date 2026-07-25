BINARY_NAME := ml-model-server
IMAGE_NAME := gcr.io/YOUR_PROJECT/ml-model-server
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
GOFLAGS := -ldflags="-s -w -X main.version=$(VERSION)"

.PHONY: all build test lint clean docker docker-push deploy help

all: lint test build

help:
	@echo "Usage:"
	@echo "  make build       - Build the binary"
	@echo "  make test        - Run all tests"
	@echo "  make lint        - Run linter"
	@echo "  make clean       - Remove build artifacts"
	@echo "  make docker      - Build Docker image"
	@echo "  make docker-push - Push Docker image"
	@echo "  make deploy      - Deploy to Kubernetes"
	@echo "  make terraform   - Apply Terraform"
	@echo "  make proto       - Generate protobuf code"

build:
	CGO_ENABLED=0 go build $(GOFLAGS) -o bin/$(BINARY_NAME) ./cmd/server

test:
	go test -v -race -count=1 ./...

test-cover:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

lint:
	golangci-lint run ./...

fmt:
	gofmt -s -w .
	goimports -w .

clean:
	rm -rf bin/ coverage.out coverage.html

docker:
	docker build -t $(IMAGE_NAME):$(VERSION) .
	docker tag $(IMAGE_NAME):$(VERSION) $(IMAGE_NAME):latest

docker-push:
	docker push $(IMAGE_NAME):$(VERSION)
	docker push $(IMAGE_NAME):latest

deploy:
	kubectl apply -f deploy/k8s/serving.yaml
	kubectl apply -f deploy/k8s/deployment.yaml

deploy-status:
	kubectl get pods -l app=ml-model-server
	kubectl get pods -l app=tf-serving
	kubectl get hpa

deploy-logs:
	kubectl logs -l app=ml-model-server --tail=100 -f
	kubectl logs -l app=tf-serving --tail=100 -f

tf-init:
	cd deploy/terraform && terraform init

tf-plan:
	cd deploy/terraform && terraform plan -var="project_id=$(GCP_PROJECT_ID)"

tf-apply:
	cd deploy/terraform && terraform apply -var="project_id=$(GCP_PROJECT_ID)" -auto-approve

tf-destroy:
	cd deploy/terraform && terraform destroy -var="project_id=$(GCP_PROJECT_ID)" -auto-approve

proto:
	protoc --go_out=. --go-grpc_out=. proto/*.proto

run-local:
	ENV=development LOG_LEVEL=debug go run ./cmd/server

go.sum:
	go mod tidy
