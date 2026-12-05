BINARY := local-ai-lite
LDFLAGS := -s -w

.PHONY: all build build-web build-android dev-backend dev-web clean

all: build

build-web:
	npm --prefix web install
	npm --prefix web run build

build: build-web
	CGO_ENABLED=0 go build -ldflags="$(LDFLAGS)" -o dist/$(BINARY) .

build-android: build-web
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="$(LDFLAGS) -X local-ai-lite/internal/backend.BuildVariant=universal" -o dist/$(BINARY)-android-universal .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="$(LDFLAGS) -X local-ai-lite/internal/backend.BuildVariant=snapdragon" -o dist/$(BINARY)-android-snapdragon .

dev-backend:
	go run .

dev-web:
	npm --prefix web run dev

clean:
	rm -rf dist web/dist
