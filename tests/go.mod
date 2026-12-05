module github.com/po-ku/personal-aidev-bridge/tests

go 1.27.0

replace github.com/po-ku/personal-aidev-bridge => ../

replace github.com/maximhq/bifrost/core => github.com/axsh/bifrost/core v0.0.0-20260907025407-e05e7f8ca72a

require (
	github.com/SherClockHolmes/webpush-go v1.4.0
	github.com/axsh/arctic-tern v0.2.17-0.20261130002458-5909803b2a21
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/golang-jwt/jwt/v5 v5.3.1 // indirect
	golang.org/x/crypto v0.55.0 // indirect
)
