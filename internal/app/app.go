package app

const (
	AppName    = "CertDNS"
	AppVersion = "1.1.0"
)

var AppUserAgent string

func init() {
	AppUserAgent = "CertDNS/" + AppVersion
}
