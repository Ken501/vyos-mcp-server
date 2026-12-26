LOCALBIN ?= $(CURDIR)/bin
CHART := charts/vyos-mcp-server
CHART_VALUES := --set vyos.url=https://vyos.example.com --set vyos.existingSecret=vyos --set auth.existingSecret=access

.PHONY: help
help: ## Show this help.
	@awk 'BEGIN {FS = ":.*##"} /^[a-z-]+:.*##/ {printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: build
build: ## Build the server into ./bin.
	go build -o $(LOCALBIN)/vyos-mcp-server .

.PHONY: test
test: ## Run the tests.
	go test ./...

.PHONY: lint
lint: ## Lint the code.
	go tool -modfile=tools/go.mod golangci-lint run

.PHONY: test-chart
test-chart: ## Install the chart in a throwaway kind cluster and test it.
	hack/test-chart.sh

.PHONY: helm-lint
helm-lint: ## Lint and render the Helm chart.
	helm lint $(CHART) --strict $(CHART_VALUES)
	helm template test $(CHART) $(CHART_VALUES) > /dev/null
	helm template test $(CHART) $(CHART_VALUES) --set ingress.enabled=true --set ingress.host=mcp.example.com --set vyos.caConfigMap=ca > /dev/null
