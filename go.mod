module github.com/nasalifya/naegisq

go 1.24

require (
	github.com/cloudflare/circl v1.6.1
	github.com/ncruces/go-sqlite3 v0.27.1
	golang.org/x/term v0.33.0
)

require (
	github.com/ncruces/julianday v1.0.0 // indirect
	github.com/tetratelabs/wazero v1.9.0 // indirect
	golang.org/x/sys v0.34.0 // indirect
)

// golang.org is blocked on some networks; GitHub mirrors the same code.
replace golang.org/x/sys => github.com/golang/sys v0.34.0

replace golang.org/x/crypto => github.com/golang/crypto v0.11.1-0.20230711161743-2e82bdd1719d

replace golang.org/x/term => github.com/golang/term v0.33.0
