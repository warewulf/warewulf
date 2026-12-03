package tpm_test

import (
	"crypto"
	"crypto/sha256"
	"testing"

	goattest "github.com/google/go-attestation/attest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/warewulf/warewulf/internal/pkg/tpm"
	"github.com/warewulf/warewulf/internal/pkg/tpm/tpmtest"
)

func pcrValues(f *tpmtest.TPM, pcrs ...int) map[int][]byte {
	values := map[int][]byte{}
	for _, i := range pcrs {
		values[i] = f.PCR(i)
	}
	return values
}

func TestReplayPCRs(t *testing.T) {
	t.Run("H-CRTM starts PCR 0 at locality 4", func(t *testing.T) {
		// As VMware Fusion's aarch64 firmware logs it: an
		// EV_EFI_HCRTM_EVENT and no StartupLocality event.
		f := tpmtest.MustNew()
		f.HCRTM([]byte("hcrtm"))
		f.Extend(0, 0x00000008, []byte("crtm version"))
		replays, err := tpm.ReplayPCRs(f.EventLog(), pcrValues(f, 0))
		require.NoError(t, err)
		assert.True(t, replays[0].Replayed)
		assert.Len(t, replays[0].Events, 2)

		// go-attestation doesn't recognize this, which is why VerifyEvidence
		// doesn't require the firmware PCRs to replay.
		el, err := goattest.ParseEventLog(f.EventLog())
		require.NoError(t, err)
		_, err = el.Verify([]goattest.PCR{{Index: 0, Digest: f.PCR(0), DigestAlg: crypto.SHA256}})
		assert.Error(t, err)
	})
	t.Run("StartupLocality", func(t *testing.T) {
		f := tpmtest.MustNew()
		f.StartupLocality(3)
		f.Extend(0, 0x00000008, []byte("crtm version"))
		replays, err := tpm.ReplayPCRs(f.EventLog(), pcrValues(f, 0))
		require.NoError(t, err)
		assert.True(t, replays[0].Replayed)
		assert.Len(t, replays[0].Events, 1, "the StartupLocality event extends nothing")
	})
	t.Run("unlogged extend", func(t *testing.T) {
		f := tpmtest.MustNew()
		f.Extend(7, 0x80000001, []byte("SecureBoot"))
		f.ExtendSilently(7, make([]byte, sha256.Size))
		f.ExtendSilently(2, make([]byte, sha256.Size))
		replays, err := tpm.ReplayPCRs(f.EventLog(), pcrValues(f, 2, 4, 7))
		require.NoError(t, err)
		assert.False(t, replays[7].Replayed)
		assert.Len(t, replays[7].Events, 1)
		assert.False(t, replays[2].Replayed, "a PCR changed without events")
		assert.True(t, replays[4].Replayed, "an untouched PCR without events")
		assert.NotContains(t, replays, 9, "only the given PCRs")
	})
}

func TestDiffEvents(t *testing.T) {
	ev := func(data string) goattest.Event {
		sum := sha256.Sum256([]byte(data))
		return goattest.Event{Type: 0x80000001, Data: []byte(data), Digest: sum[:]}
	}
	diff := func(old, new []goattest.Event) []string {
		var out []string
		for _, c := range tpm.DiffEvents(old, new) {
			sign := "-"
			if c.Added {
				sign = "+"
			}
			out = append(out, sign+string(c.Event.Data))
		}
		return out
	}
	a, b, c, d := ev("a"), ev("b"), ev("c"), ev("d")
	assert.Empty(t, diff([]goattest.Event{a, b}, []goattest.Event{a, b}))
	assert.Equal(t, []string{"-b", "+d"}, diff([]goattest.Event{a, b, c}, []goattest.Event{a, d, c}))
	assert.Equal(t, []string{"+b"}, diff([]goattest.Event{a, c}, []goattest.Event{a, b, c}))
	assert.Equal(t, []string{"-a", "-b"}, diff([]goattest.Event{a, b}, nil))
	other := b
	other.Type = 0x80000002
	assert.Equal(t, []string{"-b", "+b"}, diff([]goattest.Event{b}, []goattest.Event{other}), "events differ by type")
}
