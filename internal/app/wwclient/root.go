package wwclient

import (
	"compress/gzip"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/coreos/go-systemd/daemon"
	"github.com/google/uuid"
	"github.com/opencontainers/selinux/go-selinux"
	"github.com/siderolabs/go-smbios/smbios"
	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwclient/overlaydiff"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/pidfile"
	"github.com/warewulf/warewulf/internal/pkg/tpm"
	"github.com/warewulf/warewulf/internal/pkg/version"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
	"github.com/warewulf/warewulf/internal/pkg/wwurl"
)

var (
	rootCmd = &cobra.Command{
		Use:          "wwclient",
		Short:        "wwclient",
		Long:         "wwclient fetches the runtime overlay and puts it on the disk",
		RunE:         CobraRunE,
		SilenceUsage: true,
		Args:         cobra.NoArgs,
	}
	once            bool
	DebugFlag       bool
	PIDFile         string
	wwid            string
	webclient       *http.Client
	WarewulfConfArg string

	attestFlag bool
)

func init() {
	rootCmd.PersistentFlags().BoolVar(&once, "once", false, "Run once and exit")
	rootCmd.PersistentFlags().BoolVarP(&DebugFlag, "debug", "d", false, "Run with debugging messages enabled.")
	rootCmd.PersistentFlags().StringVarP(&PIDFile, "pidfile", "p", "/var/run/wwclient.pid", "PIDFile to use")
	rootCmd.PersistentFlags().StringVar(&WarewulfConfArg, "warewulfconf", "", "Set the warewulf configuration file")
	rootCmd.AddCommand(overlaydiff.GetCommand())
	rootCmd.PersistentFlags().StringVar(&wwid, "wwid", "", "Set wwid flag manually")
	rootCmd.PersistentFlags().BoolVar(&attestFlag, "attest", false, "Attest with the node's TPM, save the runtime secret, and exit (for troubleshooting; with warewulf:secure, stop the wwclient service first, as both use the same source port)")
}

// GetRootCommand returns the root cobra.Command for the application.
func GetRootCommand() *cobra.Command {
	// Run cobra
	return rootCmd
}

func CobraRunE(cmd *cobra.Command, args []string) (err error) {
	if DebugFlag {
		wwlog.SetLogLevel(wwlog.DEBUG)
	} else {
		wwlog.SetLogLevel(wwlog.INFO)
	}

	var localUUID uuid.UUID
	var tag string
	smbiosDump, smbiosErr := smbios.New()
	if smbiosErr == nil {
		localUUID, _ = uuid.Parse(smbiosDump.SystemInformation.UUID)
		tag = strings.ReplaceAll(smbiosDump.SystemEnclosure.AssetTagNumber, " ", "_")
		if tag == "Unknown" {
			dmiOut, err := exec.Command("dmidecode", "-s", "chassis-asset-tag").Output()
			if err == nil {
				chassisAssetTag := strings.TrimSpace(string(dmiOut))
				if chassisAssetTag != "" {
					tag = chassisAssetTag
				}
			}
		}
	} else {
		// Raspberry Pi serial and DUID locations
		// /sys/firmware/devicetree/base/serial-number
		// /sys/firmware/devicetree/base/chosen/rpi-duid
		piSerial, err := os.ReadFile("/sys/firmware/devicetree/base/serial-number")
		if err != nil {
			return fmt.Errorf("could not get SMBIOS info: %w", smbiosErr)
		}
		localUUID = uuid.NewSHA1(uuid.NameSpaceURL, []byte("http://raspberrypi.com/serial-number/"+string(piSerial)))
		tag = "Unknown"
	}

	wwlog.Debug("uuid: %s", localUUID.String())
	wwlog.Debug("assetkey: %s", tag)

	cmdline, err := os.ReadFile("/proc/cmdline")
	if err != nil {
		wwlog.Warn("could not read from /proc/cmdline: %s", err)
	}

	if wwid == "" && err == nil {
		wwid, err = parseWWIDFromCmdline(string(cmdline))
		if err != nil {
			return fmt.Errorf("failed to parse wwid: %w", err)
		}
	}
	// Dereference wwid from [interface] for cases that cannot have /proc/cmdline set by bootloader
	if len(wwid) > 0 && string(wwid[0]) == "[" {
		iface := wwid[1 : len(wwid)-1]
		wwid_tmp, err := os.ReadFile(fmt.Sprintf("/sys/class/net/%s/address", iface))
		if err != nil {
			return fmt.Errorf("'wwid' cannot be dereferenced from /sys/class/net: %w", err)
		}
		wwid = strings.TrimSuffix(string(wwid_tmp), "\n")
		wwlog.Info("dereferencing wwid from [%s] to %s", iface, wwid)
	}

	wwlog.Debug("wwid: %s", wwid)

	conf := warewulfconf.Get()
	if WarewulfConfArg != "" {
		err = conf.Read(WarewulfConfArg, false)
	} else if os.Getenv("WAREWULFCONF") != "" {
		err = conf.Read(os.Getenv("WAREWULFCONF"), false)
	} else {
		err = conf.Read(warewulfconf.ConfigFile, false)
	}
	if err != nil {
		return
	}
	pid, err := pidfile.Write(PIDFile)
	if err != nil {
		if pid > 0 { // wwclient is already running
			return fmt.Errorf("%v: not starting", err)
		} else { // the pidfile is stale
			wwlog.Warn("%s: starting new wwclient", err)
		}
	}
	defer cleanUp()

	wwlog.Debug("Version: %s", version.Version())

	target := "/"
	// --attest only talks to the TPM and the server.
	if !attestFlag {
		if os.Args[0] == path.Join(conf.Paths.WWClientdir, "wwclient") {
			wwlog.Warn("updating live file system: cancel now if this is in error")
			time.Sleep(5000 * time.Millisecond)
		} else {
			target = "/warewulf/wwclient-test"

			fmt.Printf("Called via: %s\n", os.Args[0])
			fmt.Printf("Runtime overlay is being put in '%s' rather than '/'\n", target)
			fmt.Printf("For full functionality call with: %s\n", path.Join(conf.Paths.WWClientdir, "wwclient"))
			err := os.MkdirAll(target, 0755)
			if err != nil {
				return fmt.Errorf("failed to create dir: %w", err)
			}
		}
	}

	localTCPAddr := net.TCPAddr{}
	if conf.WWClient != nil && conf.WWClient.Port > 0 {
		localTCPAddr.Port = int(conf.WWClient.Port)
		wwlog.Info("running from configured port %d", conf.WWClient.Port)
	} else if conf.Warewulf.Secure() {
		// Setup local port to something privileged (<1024)
		localTCPAddr.Port = 987
		wwlog.Info("running from trusted port: %d", localTCPAddr.Port)
	}

	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS13}
	if conf.Warewulf.TLSEnabled() {
		caCert, err := os.ReadFile("/warewulf/tls/warewulf.crt")
		if err != nil {
			wwlog.Error("failed to read ca cert: %s", err)
			return err
		}
		block, _ := pem.Decode(caCert)
		if block == nil {
			wwlog.Warn("failed to parse certificate PEM")
		} else if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
			wwlog.Info("using cert: %s", cert.SerialNumber)
		} else {
			wwlog.Warn("parsing cert failed: %s", err)
		}

		caCertPool := x509.NewCertPool()
		caCertPool.AppendCertsFromPEM(caCert)
		tlsConfig.RootCAs = caCertPool
	}

	webclient = &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
			Proxy:           http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				LocalAddr: &localTCPAddr,
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
				Control: func(network, address string, c syscall.RawConn) error {
					var sockoptErr error
					err := c.Control(func(fd uintptr) {
						// Set SO_REUSEADDR to allow immediate reuse of the local port
						sockoptErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
					})
					if err != nil {
						return err
					}
					if sockoptErr != nil {
						return sockoptErr
					}
					return nil
				},
			}).DialContext,
			MaxIdleConns:          100,
			IdleConnTimeout:       2 * time.Duration(conf.Warewulf.UpdateInterval) * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		},
	}

	duration := 300
	if conf.Warewulf.UpdateInterval > 0 {
		duration = conf.Warewulf.UpdateInterval
	}
	// listen on SIGHUP
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT)

	// Add a channel to signal main loop to exit gracefully
	exitChan := make(chan bool, 1)
	// SIGHUP requests an update now; one pending request is remembered while
	// an update runs.
	hup := make(chan struct{}, 1)

	ipaddr := os.Getenv("WW_IPADDR")
	if ipaddr == "" {
		if conf.Ipaddr6 != "" {
			ipaddr = conf.Ipaddr6
		} else {
			ipaddr = conf.Ipaddr
		}
	}

	port := conf.Warewulf.Port
	scheme := "http"
	if conf.Warewulf.TLSEnabled() {
		port = conf.Warewulf.TLSPort
		scheme = "https"
	}

	opts := updateOptions{
		target:    target,
		ipaddr:    ipaddr,
		port:      port,
		wwid:      wwid,
		tag:       tag,
		localUUID: localUUID,
		scheme:    scheme,
	}
	secretPath := path.Join(conf.Paths.WWClientdir, "secret")
	openTPM := openTPMAttestor(path.Join(conf.Paths.WWClientdir, "tpm", "ak.blob"), openSystemTPM)

	if attestFlag {
		secret, err := attestTPM(webclient, opts, openTPM)
		if err != nil {
			return fmt.Errorf("TPM attestation failed: %w", err)
		}
		if err := saveSecret(secretPath, secret); err != nil {
			return fmt.Errorf("saving TPM secret: %w", err)
		}
		fmt.Printf("TPM attestation succeeded; runtime secret saved to %s\n", secretPath)
		return nil
	}
	opts.secret = loadSecret(secretPath)

	go func() {
		for {
			sig := <-sigs
			switch sig {
			case syscall.SIGHUP:
				wwlog.Info("received signal: %s", sig)
				select {
				case hup <- struct{}{}:
				default:
				}
			case syscall.SIGTERM, syscall.SIGINT:
				wwlog.Info("terminating wwclient, %v", sig)
				// Signal main loop to exit gracefully
				exitChan <- true
				return
			}
		}
	}()
	return runUpdates(opts, secretPath, openTPM, time.Duration(duration)*time.Second, hup, exitChan)
}

func runUpdates(opts updateOptions, secretPath string, openTPM func() (attestor, error), interval time.Duration, hup <-chan struct{}, exitChan <-chan bool) error {
	finishedInitialSync := false
	retriedInitialSync := false
	tpmRetry := tpmRetryMin
	for {
		next := interval
		startupRetry := !finishedInitialSync && retriedInitialSync
		client := webclient
		if startupRetry {
			// Bound the extra download, including its response body.
			retryClient := *client
			retryClient.Timeout = time.Minute
			client = &retryClient
		}
		resp, err := getRuntimeOverlay(client, opts, startupRetry)
		if errors.Is(err, errTPMRequired) {
			opts.secret = nil
			_ = os.Remove(secretPath)
			secret, attestErr := attestTPM(client, opts, openTPM)
			if attestErr == nil {
				wwlog.Info("TPM attestation succeeded")
				if err := saveSecret(secretPath, secret); err != nil {
					wwlog.Warn("saving TPM secret: %s", err)
				}
				opts.secret = secret
				resp, err = getRuntimeOverlay(client, opts, startupRetry)
				if errors.Is(err, errTPMRequired) {
					attestErr = errors.New("server refused the secret it issued")
				}
			}
			if attestErr != nil {
				if once {
					return attestErr
				}
				wwlog.Error("TPM attestation failed: %s; retrying in %s", attestErr, tpmRetry)
				if waitNext(tpmRetry, hup, exitChan) {
					return nil
				}
				tpmRetry = min(2*tpmRetry, interval)
				continue
			}
		}
		if err != nil {
			return err
		}
		tpmRetry = tpmRetryMin
		err = applyRuntimeOverlay(opts.target, resp)
		_ = resp.Body.Close()
		if err != nil {
			if once || startupRetry {
				return err
			}
			wwlog.Error("%s", err)
			if !finishedInitialSync {
				retriedInitialSync = true
				next = 5 * time.Second
			} else if resp.StatusCode != http.StatusOK {
				next = max(interval, statusRetryDelay)
			}
		} else if !finishedInitialSync {
			_, _ = daemon.SdNotify(false, daemon.SdNotifyReady)
			finishedInitialSync = true
		}

		if once {
			return nil
		}
		if waitNext(next, hup, exitChan) {
			wwlog.Info("gracefully shutting down")
			return nil
		}
	}
}

// waitNext waits for next to elapse or an update request on hup, and reports
// whether exit was signalled instead.
func waitNext(next time.Duration, hup <-chan struct{}, exit <-chan bool) bool {
	timer := time.NewTimer(next)
	defer timer.Stop()
	select {
	case <-exit:
		return true
	case <-hup:
	case <-timer.C:
	}
	return false
}

// parseWWIDFromCmdline extracts the wwid parameter from kernel command line
func parseWWIDFromCmdline(cmdline string) (string, error) {
	params := strings.Fields(cmdline)

	for _, param := range params {
		if strings.HasPrefix(param, "wwid=") {
			wwid := strings.TrimPrefix(param, "wwid=")
			if wwid == "" {
				return "", fmt.Errorf("wwid parameter is empty")
			}
			return wwid, nil
		}
	}

	return "", fmt.Errorf("wwid parameter not found in kernel command line")
}

type updateOptions struct {
	target    string
	ipaddr    string
	port      int
	wwid      string
	tag       string
	localUUID uuid.UUID
	scheme    string
	secret    []byte
}

// tpmRetryMin is how long to wait after a failed TPM attestation; it doubles
// with each failure, up to the update interval.
const tpmRetryMin = 30 * time.Second

// statusRetryDelay is how long to wait after the server refuses the runtime
// overlay for a reason other than TPM attestation.
var statusRetryDelay = 60 * time.Second

// url returns the server URL for path, with the node's identifying query
// parameters.
func (o updateOptions) url(path string, extra ...[2]string) string {
	values := url.Values{}
	if o.tag != "" {
		values.Set("assetkey", o.tag)
	}
	values.Set("uuid", o.localUUID.String())
	for _, kv := range extra {
		values.Set(kv[0], kv[1])
	}
	u := url.URL{
		Scheme:   o.scheme,
		Host:     net.JoinHostPort(o.ipaddr, strconv.Itoa(o.port)),
		Path:     path,
		RawQuery: values.Encode(),
	}
	return u.String()
}

func getRuntimeOverlay(client *http.Client, options updateOptions, startupRetry bool) (*http.Response, error) {
	getURL := options.url("runtime/"+options.wwid, [2]string{"compress", "gz"})
	counter := 0
	for {
		req, err := http.NewRequest(http.MethodGet, getURL, nil)
		if err != nil {
			return nil, err
		}
		if len(options.secret) != 0 {
			req.Header.Set(tpm.SecretHeader, hex.EncodeToString(options.secret))
		}
		wwlog.Debug("making request: %s", wwurl.SanitizeURL(getURL))
		resp, err := client.Do(req)
		if err == nil {
			if resp.StatusCode == http.StatusUnauthorized && resp.Header.Get(tpm.RequiredHeader) != "" {
				_ = resp.Body.Close()
				return nil, errTPMRequired
			}
			return resp, nil
		}
		var certificateInvalidError x509.CertificateInvalidError
		var unknownAuthorityError x509.UnknownAuthorityError
		var hostnameError x509.HostnameError
		if errors.As(err, &certificateInvalidError) ||
			errors.As(err, &unknownAuthorityError) ||
			errors.As(err, &hostnameError) {
			return nil, fmt.Errorf("TLS connection failed: %w", err)
		}
		if startupRetry {
			return nil, fmt.Errorf("runtime overlay retry failed: %s", wwurl.SanitizeError(err))
		}
		if counter > 60 {
			counter = 0
		}
		if counter == 0 {
			wwlog.Error("%s", wwurl.SanitizeError(err))
		}
		counter++
		time.Sleep(time.Second)
	}
}

func applyRuntimeOverlay(target string, resp *http.Response) error {
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("runtime overlay request returned HTTP %d", resp.StatusCode)
	}

	wwlog.Info("applying runtime overlay")

	// unpack overlay into a temporary directory
	tempDir, err := os.MkdirTemp("", "wwclient-")
	if err != nil {
		return fmt.Errorf("failed to create runtime overlay temp directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(tempDir); err != nil {
			wwlog.Warn("failed to remove temp directory %s: %s", tempDir, err)
		}
	}()
	wwlog.Debug("unpacking runtime overlay to %s", tempDir)
	archive, err := gzip.NewReader(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to open compressed runtime overlay: %w", err)
	}
	defer func() { _ = archive.Close() }()
	command := exec.Command("cpio", "-imu", "--directory="+tempDir)
	command.Stdin = archive
	if err := command.Run(); err != nil {
		return fmt.Errorf("failed to unpack runtime overlay: %w", err)
	}
	// cpio can stop at the archive trailer before gzip has verified its checksum.
	if _, err := io.Copy(io.Discard, archive); err != nil {
		return fmt.Errorf("failed to read compressed runtime overlay: %w", err)
	}

	// Atomically move files from temp directory to current working directory
	err = atomicApplyOverlay(tempDir, target)
	if err != nil {
		return fmt.Errorf("failed to apply runtime overlay: %w", err)
	}
	return nil
}

func atomicApplyOverlay(srcDir, destDir string) error {
	return filepath.Walk(srcDir, func(srcPath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Calculate relative path from srcDir
		relPath, err := filepath.Rel(srcDir, srcPath)
		if err != nil {
			return err
		}

		// Skip the root directory itself
		if relPath == "." {
			return nil
		}

		destPath := filepath.Join(destDir, relPath)

		if info.IsDir() {
			// Create directory if it doesn't exist
			wwlog.Debug("ensuring directory exists: %s", destPath)
			err := os.MkdirAll(destPath, info.Mode())
			if err != nil {
				return err
			}
			// Ensure permissions are updated even if directory already existed
			wwlog.Debug("updating permissions for directory: %s", destPath)
			err = os.Chmod(destPath, info.Mode())
			if err != nil {
				return fmt.Errorf("failed to update directory permissions for %s: %w", destPath, err)
			}
			// Update ownership and timestamps
			if stat, ok := info.Sys().(*syscall.Stat_t); ok {
				wwlog.Debug("updating ownership for directory: %s", destPath)
				err := os.Chown(destPath, int(stat.Uid), int(stat.Gid))
				if err != nil {
					wwlog.Warn("failed to update ownership for directory %s: %s", destPath, err)
				}
			}
			wwlog.Debug("updating mtime for directory: %s", destPath)
			err = os.Chtimes(destPath, time.Time{}, info.ModTime())
			if err != nil {
				wwlog.Warn("failed to update timestamps for directory %s: %s", destPath, err)
			}
			return nil

		} else if info.Mode()&os.ModeSymlink != 0 {
			// Handle symbolic links
			linkTarget, err := os.Readlink(srcPath)
			if err != nil {
				return fmt.Errorf("failed to read symlink %s: %w", srcPath, err)
			}

			// Create a temporary symlink in same directory as the destination.
			// This ensures the temp file is on the same filesystem as the final
			// destination, so the rename placement is atomic.
			destParent := filepath.Dir(destPath)

			// Ensure destination directory exists
			if err := os.MkdirAll(destParent, 0755); err != nil {
				return fmt.Errorf("failed to create destination directory %s: %w", destParent, err)
			}

			tempPath := filepath.Join(destParent, fmt.Sprintf(".wwclient-tmp-%d", time.Now().UnixNano()))
			wwlog.Debug("creating temporary symlink: %s -> %s", tempPath, linkTarget)
			err = os.Symlink(linkTarget, tempPath)
			if err != nil {
				return fmt.Errorf("failed to create temporary symlink %s: %w", tempPath, err)
			}

			// Update ownership if possible (note: lchown for symlinks)
			if stat, ok := info.Sys().(*syscall.Stat_t); ok {
				wwlog.Debug("updating ownership for temporary symlink: %s", tempPath)
				err := syscall.Lchown(tempPath, int(stat.Uid), int(stat.Gid))
				if err != nil {
					wwlog.Warn("failed to update ownership for temporary symlink %s: %s", tempPath, err)
				}
			}

			// Set SELinux context on temporary symlink before moving it
			err = setSELinuxContextForDestination(tempPath, destPath)
			if err != nil {
				wwlog.Warn("failed to set SELinux context for %s: %s", tempPath, err)
			}

			// Atomic rename - this will be atomic since both files are in the same directory
			wwlog.Debug("moving symlink %s to %s", tempPath, destPath)
			err = os.Rename(tempPath, destPath)
			if err != nil {
				_ = os.Remove(tempPath)
				return fmt.Errorf("failed to atomically move symlink %s to %s: %w", tempPath, destPath, err)
			}

			return nil

		} else {
			// Check if file needs updating
			changed, err := fileChanged(srcPath, destPath)
			if err != nil {
				return fmt.Errorf("failed to check if file changed %s: %w", destPath, err)
			}

			if !changed {
				wwlog.Debug("file unchanged, skipping: %s", destPath)
				return nil
			}

			// Create a temporary file in same directory as the destination.
			// This ensures the temp file is on the same filesystem as the final
			// destination, so the rename placement is atomic.
			destParent := filepath.Dir(destPath)

			// Ensure destination directory exists
			if err := os.MkdirAll(destParent, 0755); err != nil {
				return fmt.Errorf("failed to create destination directory %s: %w", destParent, err)
			}

			tempFile, err := os.CreateTemp(destParent, ".wwclient-tmp-")
			if err != nil {
				return fmt.Errorf("failed to create temp file for %s: %w", destPath, err)
			}
			tempPath := tempFile.Name()
			_ = tempFile.Close()

			// Copy file content and metadata
			wwlog.Debug("copying file from %s to temp location %s", srcPath, tempPath)
			err = copyFile(srcPath, tempPath, info)
			if err != nil {
				_ = os.Remove(tempPath)
				return fmt.Errorf("failed to copy %s to temp location: %w", srcPath, err)
			}

			// Set SELinux context on temporary file before moving it
			err = setSELinuxContextForDestination(tempPath, destPath)
			if err != nil {
				wwlog.Warn("failed to set SELinux context for %s: %s", tempPath, err)
			}

			// Atomic rename - this will be atomic since both files are in the same directory
			// (and thus on the same filesystem)
			wwlog.Debug("moving %s to %s", tempPath, destPath)
			err = os.Rename(tempPath, destPath)
			if err != nil {
				_ = os.Remove(tempPath)
				return fmt.Errorf("failed to atomically move %s to %s: %w", tempPath, destPath, err)
			}
		}

		return nil
	})
}

func copyFile(src, dst string, srcInfo os.FileInfo) (err error) {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = srcFile.Close() }()

	dstFile, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, srcInfo.Mode())
	if err != nil {
		return err
	}
	defer func() {
		if cerr := dstFile.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()

	_, err = io.Copy(dstFile, srcFile)
	if err != nil {
		return err
	}

	// Explicitly set the permissions to match the source
	wwlog.Debug("updating permissions for file: %s", dst)
	err = os.Chmod(dst, srcInfo.Mode())
	if err != nil {
		wwlog.Warn("failed to update permissions for file %s: %s", dst, err)
	}

	// Preserve timestamps and ownership if possible
	if stat, ok := srcInfo.Sys().(*syscall.Stat_t); ok {
		wwlog.Debug("updating ownership for file: %s", dst)
		err = os.Chown(dst, int(stat.Uid), int(stat.Gid))
		if err != nil {
			wwlog.Warn("failed to update ownership for file %s: %s", dst, err)
		}
	}
	wwlog.Debug("updating mtime for file: %s", dst)
	err = os.Chtimes(dst, time.Time{}, srcInfo.ModTime())
	if err != nil {
		wwlog.Warn("failed to update timestamps for file %s: %s", dst, err)
	}

	return nil
}

func cleanUp() {
	// Close idle connections to prevent "address already in use" errors
	if webclient != nil {
		if transport, ok := webclient.Transport.(*http.Transport); ok {
			transport.CloseIdleConnections()
		}
	}
	err := pidfile.Remove(PIDFile)
	if err != nil {
		wwlog.Error("could not remove pidfile: %s", err)
	}
}

// setSELinuxContextForDestination sets the SELinux context on a temporary file or symlink
// to match what the destination path should have
func setSELinuxContextForDestination(tempPath, destPath string) error {
	if !selinux.GetEnabled() {
		wwlog.Debug("SELinux not enabled, skipping context setting for %s", tempPath)
		return nil
	}

	// Try to get the existing destination's context to preserve it.
	//
	// We prefer the existing context if the file already exists, because the
	// context is not defined by the overlay itself.
	refPath := destPath
	expectedContext, err := selinux.LfileLabel(refPath)
	if err != nil || expectedContext == "" {
		// If destination doesn't exist, compute what context it should have based on parent directory
		wwlog.Debug("unable to get context from destination %s", refPath)
		refPath = filepath.Dir(destPath)
		parentContext, err := selinux.FileLabel(refPath)
		if err != nil || parentContext == "" {
			wwlog.Debug("unable to get context from parent %s", refPath)
			return err
		}

		// Compute what the kernel would assign for a file created in this
		// parent directory
		expectedContext, err = selinux.ComputeCreateContext(parentContext, parentContext, "file")
		if err != nil || expectedContext == "" {
			wwlog.Debug("could not compute context from parent %s", refPath)
			return err
		}
	}

	// Use LsetFileLabel for symlinks (it's safe for regular files too)
	wwlog.Debug("setting context %s on temp file %s from %s", expectedContext, tempPath, refPath)
	if err := selinux.LsetFileLabel(tempPath, expectedContext); err != nil {
		wwlog.Warn("failed to set context %s for temp file %s: %s", expectedContext, tempPath, err)
		return err
	}

	return nil
}

// fileChanged checks if source and destination files differ using lightweight metadata comparison
// optimized for HPC performance requirements
func fileChanged(srcPath, destPath string) (bool, error) {
	srcInfo, err := os.Stat(srcPath)
	if err != nil {
		return false, fmt.Errorf("failed to stat source file %s: %w", srcPath, err)
	}

	destInfo, err := os.Stat(destPath)
	if os.IsNotExist(err) {
		return true, nil // File doesn't exist, needs to be created
	}
	if err != nil {
		return false, fmt.Errorf("failed to stat destination file %s: %w", destPath, err)
	}

	// Compare size and modification time - fast metadata-only check
	// Size difference always indicates change
	wwlog.Debug("%s size: %v", srcPath, srcInfo.Size())
	wwlog.Debug("%s size: %v", destPath, destInfo.Size())
	if srcInfo.Size() != destInfo.Size() {
		return true, nil
	}

	// If mod time differs, it has either changed on the server or the
	// client, so update
	wwlog.Debug("%s mod time: %v", srcPath, srcInfo.ModTime())
	wwlog.Debug("%s mod time: %v", destPath, destInfo.ModTime())
	if !srcInfo.ModTime().Equal(destInfo.ModTime()) {
		return true, nil
	}

	// Check if file permissions differ
	wwlog.Debug("%s mode: %v", srcPath, srcInfo.Mode())
	wwlog.Debug("%s mode: %v", destPath, destInfo.Mode())
	if srcInfo.Mode() != destInfo.Mode() {
		return true, nil
	}

	return false, nil
}
