package node

import (
	"fmt"
	"net"
	"strings"

	"github.com/warewulf/warewulf/internal/pkg/wwlog"

	"go.yaml.in/yaml/v4"
)

// HardwareAddr is a network hardware (MAC) address. It parses any notation
// that net.ParseMAC accepts and always formats as lower-case hexadecimal
// octets separated by colons, so a stored or rendered value is always a valid
// address in canonical form. It marshals to and from YAML and JSON as text.
// An invalid value is an error, except when read from YAML; see UnmarshalYAML.
type HardwareAddr net.HardwareAddr

// InvalidHardwareAddrError reports a value that is not a hardware address.
type InvalidHardwareAddrError struct {
	Value string
}

func (e *InvalidHardwareAddrError) Error() string {
	return fmt.Sprintf("invalid hardware address: %q", e.Value)
}

// ParseHardwareAddr parses s as a hardware address. An empty s gives an empty
// address.
func ParseHardwareAddr(s string) (HardwareAddr, error) {
	if s == "" {
		return nil, nil
	}
	mac, err := net.ParseMAC(s)
	if err != nil {
		return nil, &InvalidHardwareAddrError{Value: s}
	}
	return HardwareAddr(mac), nil
}

// MustParseHardwareAddr is ParseHardwareAddr for addresses known to be valid.
// It panics on an invalid address.
func MustParseHardwareAddr(s string) HardwareAddr {
	a, err := ParseHardwareAddr(s)
	if err != nil {
		panic(err)
	}
	return a
}

// String returns the address in canonical form, or "" for an empty address.
func (a HardwareAddr) String() string {
	if len(a) == 0 {
		return ""
	}
	return net.HardwareAddr(a).String()
}

func (a HardwareAddr) MarshalText() ([]byte, error) {
	return []byte(a.String()), nil
}

func (a *HardwareAddr) UnmarshalText(text []byte) error {
	parsed, err := ParseHardwareAddr(string(text))
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

// UnmarshalYAML parses a hardware address read from YAML, such as nodes.conf.
// Unlike UnmarshalText, it does not fail on an invalid value: it logs it and
// leaves the address unset, so that one bad value does not stop the whole
// file from loading. The value is dropped the next time the file is saved.
func (a *HardwareAddr) UnmarshalYAML(value *yaml.Node) error {
	parsed, err := ParseHardwareAddr(value.Value)
	if err != nil {
		wwlog.Warn("line %d: ignoring %v: set a valid address with 'wwctl node set <node> --netname=<name> --hwaddr=<address>'", value.Line, err)
		*a = nil
		return nil
	}
	*a = parsed
	return nil
}

// hardwareAddrFlag is a pflag.Value for a HardwareAddr. UNDEF or UNSET, in any
// case, clears the address, as it clears a string field. It does so by storing
// an empty but non-nil address, which ObjectIsEmpty counts as a value, so that
// the change is applied; Flatten then replaces it with nil.
type hardwareAddrFlag struct {
	ptr *HardwareAddr
}

func (f *hardwareAddrFlag) String() string {
	if f.ptr == nil {
		return ""
	}
	return f.ptr.String()
}

func (f *hardwareAddrFlag) Set(value string) error {
	if IsUnsetValue(strings.ToUpper(value)) {
		*f.ptr = HardwareAddr{}
		return nil
	}
	return f.ptr.UnmarshalText([]byte(value))
}

func (f *hardwareAddrFlag) Type() string {
	return "MAC"
}
