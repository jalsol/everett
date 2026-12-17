module example.com/durability

go 1.26.12

tool github.com/neria-cloud/gosim/cmd/gosim

require github.com/neria-cloud/gosim v0.9.2

require (
	github.com/dave/dst v0.27.3 // indirect
	github.com/google/go-cmp v0.6.0 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/mattn/go-sqlite3 v1.14.24 // indirect
	golang.org/x/mod v0.22.0 // indirect
	golang.org/x/sync v0.9.0 // indirect
	golang.org/x/sys v0.27.0 // indirect
	golang.org/x/tools v0.27.0 // indirect
	mvdan.cc/gofumpt v0.7.0 // indirect
)

require github.com/jalsol/everett v0.0.0

replace github.com/jalsol/everett => ../..
