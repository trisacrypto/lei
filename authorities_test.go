package lei_test

import (
	"errors"
	"regexp"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"go.trisa.dev/lei"
)

func TestRAIndex(t *testing.T) {
	testCases := []struct {
		input string
		err   error
	}{
		{"RA000001", nil},
		{"RA888888", nil},
		{"RA999999", nil},
		{"RA100001", errors.New("unknown registration authority: RA100001")},
		{"AA000001", errors.New("unknown registration authority: AA000001")},
		{"RA00009", errors.New("unknown registration authority: RA00009")},
		{"RA0000945", errors.New("unknown registration authority: RA0000945")},
		{"RA100094", errors.New("unknown registration authority: RA100094")},
	}

	for i, tc := range testCases {
		ra, err := lei.NewRA(tc.input)
		if tc.err != nil {
			require.ErrorIs(t, err, lei.ErrUnknownRA, "test case %d expected an unknown ra error")
			require.EqualError(t, err, tc.err.Error(), "test case %d expected an error", i)
			require.Equal(t, "UNKNOWN", ra.String(), "test case %d expected invalid RA", i)
		} else {
			require.Equal(t, tc.input, ra.String(), "test case %d expected a valid RA")
		}
	}
}

func TestRegistrationAuthoritiesAreSorted(t *testing.T) {
	authorities := lei.RegistrationAuthorities()
	require.True(t, sort.StringsAreSorted(authorities), "the registration authorities must be sorted")
}

// TestRegistrationAuthorityDataset checks the generated list, to catch a corrupt
// or truncated refresh before the lookups rely on it.
func TestRegistrationAuthorityDataset(t *testing.T) {
	authorities := lei.RegistrationAuthorities()
	require.Greater(t, len(authorities), 1000, "the GLEIF list should have more than a thousand codes")

	format := regexp.MustCompile(`^RA[0-9]{6}$`)
	seen := make(map[string]struct{}, len(authorities))
	for i, code := range authorities {
		require.Regexp(t, format, code, "every code should have the RA000000 format")
		require.NotContains(t, seen, code, "the list should not contain duplicates")
		seen[code] = struct{}{}

		ra, err := lei.NewRA(code)
		require.NoError(t, err, "every listed code should be found")
		require.Equal(t, lei.RegistrationAuthority(i), ra, "a code should map to its position in the list")
	}
}

func TestRegistrationAuthoritiesAreCopied(t *testing.T) {
	authorities := lei.RegistrationAuthorities()
	first := authorities[0]
	authorities[0] = "changed"
	require.Equal(t, first, lei.RegistrationAuthorities()[0], "callers should not be able to change the list")
}

func TestRAOutOfRange(t *testing.T) {
	// Inputs that sort after the last code are searched to an index past the list.
	for _, input := range []string{"RB000001", "ZZ"} {
		t.Run(input, func(t *testing.T) {
			ra, err := lei.NewRA(input)
			require.ErrorIs(t, err, lei.ErrUnknownRA, "a code after the end of the list must be unknown")
			require.Equal(t, "UNKNOWN", ra.String(), "an unknown RA must not index past the list")
			require.ErrorIs(t, lei.CheckRA(input), lei.ErrUnknownRA, "CheckRA must reject a code after the end of the list")
		})
	}

	t.Run("Index", func(t *testing.T) {
		ra := lei.RegistrationAuthority(len(lei.RegistrationAuthorities()))
		require.Equal(t, "UNKNOWN", ra.String(), "the index equal to the list length is out of range")
	})
}
