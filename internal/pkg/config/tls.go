package config

// TLSDisabledWarning explains what disabling warewulf:tls exposes.
const TLSDisabledWarning = "TLS is disabled (warewulf:tls: false): nodes cannot verify the Warewulf server, " +
	"so anything that can answer their requests can supply their runtime overlay; " +
	"see the security section of the Warewulf documentation"
