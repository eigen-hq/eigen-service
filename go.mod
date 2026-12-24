module github.com/eigen-hq/eigen-service

go 1.27.5

require github.com/eigen-hq/eigen-kit v0.0.0

require (
	github.com/arran4/golang-ical v0.4.0 // indirect
	github.com/emersion/go-imap/v2 v2.0.0-beta.10 // indirect
	github.com/emersion/go-message v0.18.2 // indirect
	github.com/emersion/go-sasl v0.0.0-20241020182733-b788ff22d5a6 // indirect
	github.com/emersion/go-smtp v0.26.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/eigen-hq/eigen-kit => ./kit
