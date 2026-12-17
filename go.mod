module github.com/johboh/prusa-driver-moonraker

go 1.27.5

require (
	github.com/gorilla/websocket v1.5.3
	github.com/prusa3d/prusa-connect/sdk v0.0.0
	github.com/stretchr/testify v1.12.1
	go.yaml.in/yaml/v3 v3.0.5
)

replace github.com/prusa3d/prusa-connect/sdk => ../prusa-connect/sdk
