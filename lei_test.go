package lei_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"go.trisa.dev/lei"
)

func TestMod97(t *testing.T) {
	testCases := []struct {
		input    string
		expected uint32
		err      error
	}{
		{"", 0, nil},
		{"1", 1, nil},
		{"02", 2, nil},
		{"96", 96, nil},
		{"97", 0, nil},
		{"98", 1, nil},
		{"9799", 2, nil},
		{"-1", 0, errors.New("invalid character at position 0: -")},
		{"123#", 0, errors.New("invalid character at position 3: #")},
	}

	for i, tc := range testCases {
		actual, err := lei.Mod97(tc.input)
		if tc.err != nil {
			require.ErrorIs(t, err, lei.ErrInvalidChar, "expected invalid char error for test case %d", i)
			require.EqualError(t, err, tc.err.Error(), "expected specified error for test case %d", i)
		} else {
			require.Equal(t, tc.expected, actual, "test case %d failed", i)
		}
	}
}

func TestHappyParse(t *testing.T) {
	testCases := []string{
		"2594007XIACKNMUAW223",
		"54930084UKLVMY22DS16",
		"213800WSGIIZCXF1P572",
		"5493000IBP32UQZ0KL24",
		"RILFO74KP1CM8P6PCT96",
	}

	for _, tc := range testCases {
		_, err := lei.Parse(tc)
		require.NoError(t, err, "expected valid lei to be returned")
	}

}

func TestMalformed(t *testing.T) {
	testCases := []struct {
		input string
		err   error
	}{
		{"2594007XIACKNUAW223", lei.ErrInvalidLength},
		{"2594007XIACKNUAW22334", lei.ErrInvalidLength},
		{"2594007XIACKNMUAW224", lei.ErrInvalidChecksum},
		{"5493000IBP#2UQZ0KL24", lei.ErrInvalidChar},
	}

	for i, tc := range testCases {
		_, err := lei.Parse(tc.input)
		require.ErrorIs(t, err, tc.err, "expected malformed error for test case %d", i)
	}
}

func TestCheckDigits(t *testing.T) {
	// Each LEI has a correct checksum, so only the check digits can reject it.
	testCases := []struct {
		name  string
		input string
		err   string
	}{
		{"letter first", "2594007XIACKNMUAW2C4", "invalid character at position 18: C"},
		{"letter second", "2594007XIACKNMUAW20R", "invalid character at position 19: R"},
		{"both letters", "2594007XIACKNMUAW2BY", "invalid character at position 18: B"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			checksum, err := lei.Mod97(tc.input)
			require.NoError(t, err, "the test LEI should only contain valid characters")
			require.Equal(t, uint32(1), checksum, "the test LEI should have a correct checksum")

			_, err = lei.Parse(tc.input)
			require.ErrorIs(t, err, lei.ErrInvalidChar, "a letter check digit should be an invalid character")
			require.EqualError(t, err, tc.err, "the error should locate the first letter check digit")
		})
	}
}

func TestRandom(t *testing.T) {
	made := make(map[lei.LEI]struct{})
	for i := 0; i < 100; i++ {
		entity := lei.Random()
		require.NoError(t, entity.Check(), "random did not generate a valid LEI")
		made[entity] = struct{}{}
	}
	require.Len(t, made, 100, "expected 100 different, random LEIs to be generated")
}
