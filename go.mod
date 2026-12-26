module github.com/phsc84/desksafe

go 1.27.5

require (
	github.com/ProtonMail/go-crypto v1.5.2
	github.com/pdfcpu/pdfcpu v0.16.4
	github.com/phsc84/safekit v0.7.0
	github.com/tetratelabs/wazero v1.12.0
	golang.org/x/image v0.49.0
	golang.org/x/sys v0.51.0
	golang.org/x/text v0.45.0
)

require (
	github.com/BurntSushi/toml v1.4.1-0.20240526193622-a339e1f7089c // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/cloudflare/circl v1.6.5 // indirect
	github.com/hhrutter/tiff v1.0.8 // indirect
	github.com/mattn/go-runewidth v0.0.34 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/exp/typeparams v0.0.0-20231108232855-2478ac86f678 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/telemetry v0.0.0-20261209163622-71384a4e5764 // indirect
	golang.org/x/tools v0.54.0 // indirect
	golang.org/x/vuln v1.11.0 // indirect
	honnef.co/go/tools v0.8.2 // indirect
)

tool (
	github.com/phsc84/safekit/cmd/ci
	github.com/phsc84/safekit/cmd/licences
	github.com/phsc84/safekit/cmd/quality
	github.com/phsc84/safekit/cmd/winres
	golang.org/x/tools/cmd/deadcode
	golang.org/x/vuln/cmd/govulncheck
	honnef.co/go/tools/cmd/staticcheck
)
