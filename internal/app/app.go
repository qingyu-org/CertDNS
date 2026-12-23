package app

const (
	AppName    = "CertDNS"
	AppVersion = "1.5.0"
)

var AppUserAgent string

func init() {
	AppUserAgent = "CertDNS/" + AppVersion
}
