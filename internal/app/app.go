package app

var (
	AppName      = "Qingyu CertDNS"
	AppVersion   = "1.0.0"
	AppUserAgent string
)

func init() {
	AppUserAgent = "QingyuCertDNS/" + AppVersion
}
