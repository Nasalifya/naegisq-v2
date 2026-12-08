module github.com/nasalifya/naegisq

go 1.24

require github.com/cloudflare/circl v1.6.1

require golang.org/x/sys v0.10.0 // indirect

// golang.org is blocked on some networks; GitHub mirrors the same code.
replace golang.org/x/sys => github.com/golang/sys v0.10.0

replace golang.org/x/crypto => github.com/golang/crypto v0.11.1-0.20230711161743-2e82bdd1719d
