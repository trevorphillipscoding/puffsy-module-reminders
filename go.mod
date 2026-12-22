module github.com/trevorphillipscoding/puffsy-module-reminders

go 1.26

require github.com/trevorphillipscoding/puffsy-sdk v0.3.0

require (
	github.com/tetratelabs/wazero v1.12.0 // indirect
	golang.org/x/sys v0.44.0 // indirect
)

// While puffsy's milestone 4 is built, the Module builds against the SDK
// checked out beside it. Replace this with the published tag once it's out.
replace github.com/trevorphillipscoding/puffsy-sdk => ../sdk

tool github.com/trevorphillipscoding/puffsy-sdk/cmd/puffsy
