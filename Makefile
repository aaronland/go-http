# Vendoring can't be used in workspace mode, including when go.work is in a parent directory.
GOMOD=$(shell case "$$(go env GOWORK)" in (""|off) echo vendor ;; (*) echo readonly ;; esac)
LDFLAGS=-s -w

vuln:
	govulncheck -show verbose ./...

cli:
	go build -mod $(GOMOD) -ldflags="$(LDFLAGS)" -o bin/jwt-secret cmd/auth/jwt-secret/main.go
	go build -mod $(GOMOD) -ldflags="$(LDFLAGS)" -o bin/encrypted-cookie cmd/cookie/encrypted-cookie/main.go
	go build -mod $(GOMOD) -ldflags="$(LDFLAGS)" -o bin/encrypted-crumb cmd/crumb/encrypted-crumb/main.go
	go build -mod $(GOMOD) -ldflags="$(LDFLAGS)" -o bin/fileserver cmd/fileserver/fileserver/main.go

FUZZTIME=30s

fuzz:
	go test ./crumb    -run '^$$' -fuzz FuzzEncryptedCrumbValidate -fuzztime $(FUZZTIME)
	go test ./sanitize -run '^$$' -fuzz FuzzGetString              -fuzztime $(FUZZTIME)
	go test ./cookie   -run '^$$' -fuzz FuzzEncryptedCookieGet     -fuzztime $(FUZZTIME)

# Run a server, at http://localhost:8080, whose only page is protected by an ALTCHA gate.
# .PHONY because there is also an "altcha" directory.
.PHONY: altcha

altcha:
	go run -mod $(GOMOD) cmd/altcha/example/main.go

INITIAL_VIEW=-122.384292,37.621131,13

map-example:
	go run cmd/map-config-example/main.go \
		-leaflet-pane hello=100 \
		-leaflet-pane world=200 \
		-initial-view '$(INITIAL_VIEW)'

map-example-pm:
	go run cmd/map-config-example/main.go \
		-initial-view '$(INITIAL_VIEW)' \
		-map-provider protomaps \
		-protomaps-max-data-zoom 14 \
		-map-tile-uri 'file://$(CWD)/fixtures/sfo.pmtiles'

map-example-pm-paint:
	go run cmd/map-config-example/main.go \
		-initial-view '$(INITIAL_VIEW)' \
		-map-provider protomaps-paint \
		-protomaps-max-data-zoom 14 \
		-map-tile-uri 'file://$(CWD)/fixtures/sfo.pmtiles'

map-example-pm-raster:
	go run cmd/map-config-example/main.go \
		-initial-view '$(INITIAL_VIEW)' \
		-map-provider protomaps-raster \
		-protomaps-max-data-zoom 14 \
		-map-tile-uri https://static.sfomuseum.org/aerial/1936.pmtiles

map-example-pm-ml:
	go run cmd/map-config-example/main.go \
		-initial-view '$(INITIAL_VIEW)' \
		-map-provider protomaps-ml \
		-protomaps-max-data-zoom 14 \
		-map-tile-uri 'file://$(CWD)/fixtures/sfo.pmtiles'

bump-version:
	perl -i -p -e 's/github.com\/aaronland\/go-http\/$(OLD)/github.com\/aaronland\/go-http\/$(NEW)/g' go.mod
	find . -name '*.go' | xargs perl -i -p -e 's/github.com\/aaronland\/go-http\/$(OLD)/github.com\/aaronland\/go-http\/$(NEW)/g'
	find . -name '*.md' | xargs perl -i -p -e 's/github.com\/aaronland\/go-http\/$(OLD)/github.com\/aaronland\/go-http\/$(NEW)/g'
