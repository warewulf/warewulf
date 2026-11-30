package tpm

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/google/go-attestation/attest"
)

// FormatEventData returns a human-readable representation of the event data
func FormatEventData(event attest.Event) string {
	switch event.Type {
	case attest.EventType(0x0000000D), // EV_IPL
		attest.EventType(0x00000008), // EV_S_CRTM_VERSION
		attest.EventType(0x00000005), // EV_ACTION
		attest.EventType(0x80000007): // EV_EFI_ACTION
		return cleanString(string(event.Data))

	case attest.EventType(0x00000004): // EV_SEPARATOR
		if len(event.Data) == 4 {
			val := binary.LittleEndian.Uint32(event.Data)
			return fmt.Sprintf("Separator: 0x%08x", val)
		}
		return "Separator (invalid length)"

	case attest.EventType(0x80000001), // EV_EFI_VARIABLE_DRIVER_CONFIG
		attest.EventType(0x80000002), // EV_EFI_VARIABLE_BOOT
		attest.EventType(0x800000e0): // EV_EFI_VARIABLE_AUTHORITY
		if name, err := parseUEFIVariableName(event.Data); err == nil {
			return fmt.Sprintf("Variable: %s", name)
		}
		return "UEFI Variable (parse error)"

	case attest.EventType(0x80000003), // EV_EFI_BOOT_SERVICES_APPLICATION
		attest.EventType(0x80000004), // EV_EFI_BOOT_SERVICES_DRIVER
		attest.EventType(0x80000005): // EV_EFI_RUNTIME_SERVICES_DRIVER
		if path, err := parseEFIImageLoadPath(event.Data); err == nil {
			return fmt.Sprintf("Image Load: %s", path)
		}
		return "Image Load (parse error)"

	default:
		if isPrintable(event.Data) {
			return cleanString(string(event.Data))
		}
		return hex.EncodeToString(event.Data)
	}
}

// isPrintable returns true if more than 90% of the data is printable ASCII.
func isPrintable(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	printable := 0
	for _, b := range data {
		if b >= 32 && b <= 126 {
			printable++
		}
	}
	return float64(printable)/float64(len(data)) > 0.9
}

// cleanString removes non-printable characters from a string.
func cleanString(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s))
}

type efiGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// parseUEFIVariableName parses a UEFI variable name from a byte slice.
func parseUEFIVariableName(data []byte) (string, error) {
	r := bytes.NewReader(data)
	var header struct {
		VariableName       efiGUID
		UnicodeNameLength  uint64
		VariableDataLength uint64
	}
	if err := binary.Read(r, binary.LittleEndian, &header); err != nil {
		return "", err
	}
	if header.UnicodeNameLength > 2048 {
		return "", fmt.Errorf("name too long")
	}
	nameBuf := make([]uint16, header.UnicodeNameLength)
	if err := binary.Read(r, binary.LittleEndian, &nameBuf); err != nil {
		return "", err
	}
	return string(utf16.Decode(nameBuf)), nil
}

// parseEFIImageLoadPath parses an EFI image load path from a byte slice.
func parseEFIImageLoadPath(data []byte) (string, error) {
	r := bytes.NewReader(data)
	var header struct {
		LoadAddr      uint64
		Length        uint64
		LinkAddr      uint64
		DevicePathLen uint64
	}
	if err := binary.Read(r, binary.LittleEndian, &header); err != nil {
		return "", err
	}
	return fmt.Sprintf("Addr: 0x%x, Len: %d", header.LoadAddr, header.Length), nil
}

const (
	evNoAction      = attest.EventType(0x00000003)
	evEFIHCRTMEvent = attest.EventType(0x80000010)
)

// Replay is the result of replaying one PCR's events from an event log.
type Replay struct {
	// Events are the events that extended the PCR, in order.
	Events []attest.Event
	// Replayed reports whether Events reproduce the PCR's value.
	Replayed bool
}

// ReplayPCRs replays the SHA-256 events of log for each PCR in pcrs. It is
// for display, to show which events can be trusted, and is not part of
// attestation; see VerifyEvidence.
//
// PCR 0 starts at the startup locality: 4 if the log has an H-CRTM event,
// otherwise the locality of a StartupLocality event, otherwise 0.
func ReplayPCRs(log []byte, pcrs map[int][]byte) (map[int]Replay, error) {
	el, err := attest.ParseEventLog(log)
	if err != nil {
		return nil, fmt.Errorf("parsing event log: %v", err)
	}
	var locality byte
	hcrtm := false
	replays := make(map[int]Replay, len(pcrs))
	for _, e := range el.Events(attest.HashSHA256) {
		if _, ok := pcrs[e.Index]; !ok {
			continue
		}
		if e.Type == evNoAction {
			if e.Index == 0 && len(e.Data) == 17 && strings.HasPrefix(string(e.Data), "StartupLocality") {
				locality = e.Data[16]
			}
			continue
		}
		if e.Index == 0 && e.Type == evEFIHCRTMEvent {
			hcrtm = true
		}
		r := replays[e.Index]
		r.Events = append(r.Events, e)
		replays[e.Index] = r
	}
	if hcrtm {
		locality = 4
	}
	for i, want := range pcrs {
		r := replays[i]
		value := make([]byte, sha256.Size)
		if i == 0 {
			value[len(value)-1] = locality
		}
		r.Replayed = true
		for _, e := range r.Events {
			if len(e.Digest) != sha256.Size {
				r.Replayed = false
				break
			}
			sum := sha256.Sum256(append(value, e.Digest...))
			value = sum[:]
		}
		r.Replayed = r.Replayed && bytes.Equal(value, want)
		replays[i] = r
	}
	return replays, nil
}

// EventChange is an event removed from or added to a PCR's events.
type EventChange struct {
	Added bool
	Event attest.Event
}

// DiffEvents returns the events removed from old and added in new, in log
// order. Events are equal if their type and digest are.
func DiffEvents(old, new []attest.Event) []EventChange {
	same := func(a, b attest.Event) bool { return a.Type == b.Type && bytes.Equal(a.Digest, b.Digest) }
	// lcs[i][j] is the length of the longest common subsequence of old[i:]
	// and new[j:].
	lcs := make([][]int, len(old)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(new)+1)
	}
	for i := len(old) - 1; i >= 0; i-- {
		for j := len(new) - 1; j >= 0; j-- {
			if same(old[i], new[j]) {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var changes []EventChange
	i, j := 0, 0
	for i < len(old) || j < len(new) {
		switch {
		case i < len(old) && j < len(new) && same(old[i], new[j]):
			i, j = i+1, j+1
		case i < len(old) && (j == len(new) || lcs[i+1][j] >= lcs[i][j+1]):
			changes = append(changes, EventChange{Event: old[i]})
			i++
		default:
			changes = append(changes, EventChange{Added: true, Event: new[j]})
			j++
		}
	}
	return changes
}
