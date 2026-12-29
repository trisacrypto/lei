package lei

import (
	"slices"
	"strings"
)

// A RegistrationAuthority is an enumeration of the GLEIF authorities that can issue
// LEI identifiers. The RegistrationAuthority is primarily used for validating that a
// string is one of the specified RAs in the GLEIF code-list.
// See <https://www.gleif.org/en/about-lei/code-lists/gleif-registration-authorities-list>
type RegistrationAuthority int16

const (
	numAuthorities = RegistrationAuthority(len(registrationAuthorities))
)

// Create a RegistrationAuthority from a string and verify that it is valid.
func NewRA(ra string) (RegistrationAuthority, error) {
	ra = strings.ToUpper(ra)
	i, ok := slices.BinarySearch(registrationAuthorities[:], ra)
	if !ok {
		return -1, UnknownRA(ra)
	}
	return RegistrationAuthority(i), nil
}

// Check that the RegistrationAuthority string is valid.
func CheckRA(ra string) error {
	_, err := NewRA(ra)
	return err
}

func (r RegistrationAuthority) String() string {
	if r < 0 || r >= numAuthorities {
		return "UNKNOWN"
	}
	return registrationAuthorities[r]
}

// Returns the list of available registration authorities.
func RegistrationAuthorities() []string {
	return slices.Clone(registrationAuthorities[:])
}
