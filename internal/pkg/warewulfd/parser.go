package warewulfd

import (
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/pkg/errors"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/tpm"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
	"github.com/warewulf/warewulf/internal/pkg/wwurl"
)

// requestContext holds the validated results of the parsed request
type requestContext struct {
	conf       *warewulfconf.WarewulfYaml
	rinfo      parsedRequest
	remoteNode node.Node
	// security records what authenticated the request, for node status.
	security string
}

// initHandleRequest performs common initial request parsing, security checks,
// node lookup, and asset key validation. On error, it writes the HTTP error
// response and returns a non-nil error so the caller can simply return.
func initHandleRequest(w http.ResponseWriter, req *http.Request) (*requestContext, error) {
	wwlog.Debug("Requested URL: %s", wwurl.SanitizeURL(req.URL.String()))
	conf := warewulfconf.Get()
	rinfo, err := parseRequest(req)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		wwlog.ErrorExc(err, "Bad status")
		return nil, err
	}

	wwlog.Debug("stage: %s", rinfo.stage)

	wwlog.Info("request from hwaddr:%s ipaddr:%s | stage:%s", rinfo.hwaddr, req.RemoteAddr, rinfo.stage)

	if rinfo.remoteport >= 1024 && requiresPrivilegedPort(rinfo.stage, conf.Warewulf) {
		route := rinfo.stage
		if strings.HasPrefix(route, "tpm-") {
			route = "runtime"
		}
		hint := ""
		if rinfo.stage == "system" {
			hint = "; nodes must use two-stage boot with an initramfs built by \"wwctl image initfs build\""
		}
		wwlog.Denied("non-privileged port %d for %s overlay from %s (warewulf:secure includes %q%s)",
			rinfo.remoteport, route, req.RemoteAddr, route, hint)
		w.WriteHeader(http.StatusForbidden)
		return nil, fmt.Errorf("non-privileged port")
	}

	// An anonymous iPXE download must not discover a node. Discovery claims
	// a discoverable node that has an asset key only for a request that
	// presents that key, so an EFI boot file request, which firmware sends
	// without one, can discover only a node that has no asset key.
	var remoteNode node.Node
	if rinfo.hwaddr == "" {
		remoteNode = node.EmptyNode()
	} else {
		var err error
		remoteNode, err = GetOrDiscoverNode(rinfo.hwaddr, rinfo.assetkey, conf.Warewulf.AutobuildOverlays())
		if err != nil && err != node.ErrNoUnconfigured {
			wwlog.ErrorExc(err, "")
			w.WriteHeader(http.StatusServiceUnavailable)
			return nil, err
		}
	}

	// Firmware cannot send an asset key, and EFI boot files are not secret.
	efiboot := rinfo.stage == "efiboot"

	if !efiboot && remoteNode.AssetKey != "" && remoteNode.AssetKey != rinfo.assetkey {
		w.WriteHeader(http.StatusUnauthorized)
		wwlog.Denied("incorrect asset key for node %s:", remoteNode.Id())
		updateStatus(&NodeStatus{
			NodeName: remoteNode.Id(),
			Stage:    rinfo.stage,
			Sent:     "BAD_ASSET",
			Ipaddr:   rinfo.ipaddr,
		})
		return nil, fmt.Errorf("incorrect asset key")
	}

	ctx := &requestContext{
		conf:       conf,
		rinfo:      rinfo,
		remoteNode: remoteNode,
	}
	if !efiboot && remoteNode.AssetKey != "" {
		ctx.security = "ASSET"
	}
	return ctx, nil
}

// requiresPrivilegedPort reports whether warewulf:secure requires a
// privileged source port for the overlay stage. The TPM stages release the
// runtime overlay, so they follow the runtime setting.
func requiresPrivilegedPort(stage string, conf *warewulfconf.WarewulfConf) bool {
	switch {
	case stage == "runtime", strings.HasPrefix(stage, "tpm-"):
		return conf.SecureRuntime()
	case stage == "system":
		return conf.SecureSystemOverlay()
	}
	return false
}

type parsedRequest struct {
	hwaddr     string
	ipaddr     string
	remoteport int
	assetkey   string
	tpmSecret  []byte
	uuid       string
	stage      string
	efifile    string
	compress   string
}

// parseHwaddr returns hwaddr in canonical form: lower-case hexadecimal octets
// separated by colons, whichever notation net.ParseMAC accepted. An empty
// hwaddr is returned unchanged; anything else that is not a hardware address
// is an error.
func parseHwaddr(hwaddr string) (string, error) {
	if hwaddr == "" {
		return "", nil
	}
	mac, err := net.ParseMAC(hwaddr)
	if err != nil {
		return "", fmt.Errorf("invalid hardware address %q", hwaddr)
	}
	return mac.String(), nil
}

// parseRequest extracts provisioning parameters from an HTTP request. The
// stage and hwaddr are taken from the URL path, with fallbacks to query
// parameters and ARP cache lookup for hwaddr. Stage aliases (e.g.
// "container", "overlay-system") are normalized to their canonical names.
//
// See userdocs/server/routes.rst for more information.
func parseRequest(req *http.Request) (parsedRequest, error) {
	var ret parsedRequest
	var err error

	path_parts := strings.Split(req.URL.Path, "/")

	// initial stage passed in the url path /[stage]/hwaddr
	if len(path_parts) < 2 {
		return ret, errors.New("path missing initial stage: " + req.URL.Path)
	}
	ret.stage = path_parts[1]

	// prefer stage from query string for provision stage
	if ret.stage == "provision" && len(req.URL.Query()["stage"]) > 0 {
		ret.stage = req.URL.Query()["stage"][0]
	}

	// map the requested stage to a known stage
	switch ret.stage {
	case "provision":
		ret.stage = "ipxe"
	case "container":
		ret.stage = "image"
	case "overlay-system":
		ret.stage = "system"
	case "overlay-runtime":
		ret.stage = "runtime"
	}

	if ret.stage == "" {
		return ret, errors.New("no stage specified: " + req.URL.RawQuery)
	}

	if len(path_parts) > 2 {
		switch ret.stage {
		case "efiboot":
			// /efiboot/{file}: no wwid in path; identified via ARP
			ret.efifile = strings.Join(path_parts[2:], "/")
		case "tpm":
			// /tpm/{op}[/wwid]
			ret.stage = "tpm-" + path_parts[2]
			if len(path_parts) > 3 {
				if ret.hwaddr, err = parseHwaddr(path_parts[3]); err != nil {
					return ret, err
				}
			}
		default:
			if ret.hwaddr, err = parseHwaddr(path_parts[2]); err != nil {
				return ret, err
			}
		}
	}

	remoteAddrPort, err := netip.ParseAddrPort(req.RemoteAddr)
	if err != nil {
		return ret, errors.New("could not parse remote address")
	}
	ret.ipaddr = remoteAddrPort.Addr().String()
	if ret.ipaddr == "" {
		return ret, errors.New("could not obtain ipaddr from HTTP request")
	}
	ret.remoteport = int(remoteAddrPort.Port())
	if ret.remoteport == 0 {
		return ret, errors.New("could not obtain remote port from HTTP request: " + req.RemoteAddr)
	}

	if ret.efifile == "" && len(req.URL.Query()["file"]) > 0 {
		ret.efifile = req.URL.Query()["file"][0]
	}

	if ret.hwaddr == "" && len(req.URL.Query()["wwid"]) > 0 {
		if ret.hwaddr, err = parseHwaddr(req.URL.Query()["wwid"][0]); err != nil {
			return ret, err
		}
	}
	if ret.hwaddr == "" {
		if hwaddr, err := parseHwaddr(ArpFind(ret.ipaddr)); err == nil && hwaddr != "" {
			ret.hwaddr = hwaddr
			wwlog.Verbose("using %s from arp cache for %s", ret.hwaddr, ret.ipaddr)
		}
	}
	if ret.hwaddr == "" {
		_, ok := servableIpxeFile(warewulfconf.Get(), ret.efifile)
		if ret.stage != "efiboot" || !ok {
			return ret, errors.New("unable to determine wwid: " + req.URL.RawQuery)
		}
	}

	if len(req.URL.Query()["assetkey"]) > 0 {
		ret.assetkey = req.URL.Query()["assetkey"][0]
	}
	if h := req.Header.Get(tpm.SecretHeader); h != "" {
		secret, err := hex.DecodeString(h)
		if err != nil {
			return ret, errors.New("malformed " + tpm.SecretHeader + " header")
		}
		ret.tpmSecret = secret
	}
	if len(req.URL.Query()["uuid"]) > 0 {
		ret.uuid = req.URL.Query()["uuid"][0]
	}

	if len(req.URL.Query()["compress"]) > 0 {
		ret.compress = req.URL.Query()["compress"][0]
		if ret.compress != "" && ret.compress != "gz" {
			return ret, errors.New("unsupported compression: " + ret.compress)
		}
	}
	return ret, nil
}
