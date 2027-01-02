package app

const (
	AppName    = "CertDNS"
	AppVersion = "1.6.1"
)

var AppUserAgent string

func init() {
	AppUserAgent = "CertDNS/" + AppVersion
}
