package app

const (
	AppName    = "CertDNS"
	AppVersion = "1.2.0"
)

var AppUserAgent string

func init() {
	AppUserAgent = "CertDNS/" + AppVersion
}
