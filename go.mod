module github.com/phsc84/desksafe

go 1.27.5

require (
	github.com/ProtonMail/go-crypto v1.5.2
	github.com/pdfcpu/pdfcpu v0.16.4
	github.com/phsc84/safekit v0.6.0
	github.com/tetratelabs/wazero v1.12.0
	golang.org/x/image v0.49.0
	golang.org/x/sys v0.51.0
	golang.org/x/text v0.45.0
)

require (
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/cloudflare/circl v1.6.5 // indirect
	github.com/hhrutter/tiff v1.0.8 // indirect
	github.com/mattn/go-runewidth v0.0.34 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/crypto v0.62.0 // indirect
)

tool (
	github.com/phsc84/safekit/cmd/ci
	github.com/phsc84/safekit/cmd/quality
	github.com/phsc84/safekit/cmd/winres
)
