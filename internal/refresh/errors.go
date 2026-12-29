package main

import "errors"

var (
	ErrNoCSVLink    = errors.New("no GLEIF Registration Authorities CSV link found on the landing page")
	ErrNoCodeColumn = errors.New("the GLEIF CSV has no Registration Authority Code column")
	ErrInvalidCode  = errors.New("invalid Registration Authority code")
	ErrNoCodes      = errors.New("the GLEIF CSV contains no Registration Authority codes")
	ErrHTTPStatus   = errors.New("unexpected HTTP status")
)
