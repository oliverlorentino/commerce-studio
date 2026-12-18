.PHONY: build check verify

build:
	npm run build --prefix web
	go build -o studio ./cmd/studio

check:
	test -z "$$(gofmt -l cmd internal)"
	go vet ./...
	go test -race ./...
	cd web && ./node_modules/.bin/prettier --check src tests

verify: check build
	npm test --prefix web
