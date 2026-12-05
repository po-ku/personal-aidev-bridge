module github.com/po-ku/personal-aidev-bridge/features/web

go 1.27.0

require (
	github.com/SherClockHolmes/webpush-go v1.4.0
	github.com/po-ku/personal-aidev-bridge v0.0.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/golang-jwt/jwt/v5 v5.2.1 // indirect
	golang.org/x/crypto v0.31.0 // indirect
)

replace github.com/po-ku/personal-aidev-bridge => ../../

replace github.com/maximhq/bifrost/core => github.com/axsh/bifrost/core v0.0.0-20260907025407-e05e7f8ca72a
