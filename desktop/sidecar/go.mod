module github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar

go 1.26.11

require (
	github.com/HakanAplikasyonu/hakan-app-go/backend v0.0.0
	github.com/centrifugal/centrifuge-go v0.13.0
	github.com/chromedp/cdproto v0.160.12
	github.com/chromedp/chromedp v0.24.0
	github.com/furkanmeclis/go-ubltr v0.1.0
	github.com/microsoft/go-mssqldb v1.12.0
	github.com/shopspring/decimal v1.6.0
	golang.org/x/net v0.63.0
	golang.org/x/text v0.44.0
)

require (
	github.com/centrifugal/fdelta v0.0.3 // indirect
	github.com/centrifugal/protocol v0.23.1 // indirect
	github.com/dlclark/regexp2 v1.12.0 // indirect
	github.com/go-json-experiment/json v0.0.0-20260213210345-44df1a37e875 // indirect
	github.com/golang-sql/civil v0.0.0-20220223132316-b832511892a9 // indirect
	github.com/golang-sql/sqlexp v0.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/gorilla/websocket v1.5.4-0.20240701034025-d67f41855da4 // indirect
	github.com/jpillora/backoff v1.0.0 // indirect
	github.com/lestrrat-go/helium v0.7.0 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

// Sidecar, backend ile aynı Go paketlerini kullanır (docs/01 §4.2, D5).
// Monorepo içinden çözülür; ayrı sürümlenmez.
replace github.com/HakanAplikasyonu/hakan-app-go/backend => ../../backend
