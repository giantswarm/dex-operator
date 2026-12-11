package idp

import (
	"errors"

	"github.com/giantswarm/microerror"
)

var invalidConfigError = &microerror.Error{
	Kind: "invalidConfigError",
}

// IsInvalidcConfig asserts invalidConfigError.
func IsInvalidConfig(err error) bool {
	return microerror.Cause(err) == invalidConfigError
}

// providerFailedError reports the providers whose app could not be created or
// updated, while the other providers were still processed.
type providerFailedError struct {
	errs []error
}

func (e *providerFailedError) Error() string {
	return errors.Join(e.errs...).Error()
}

func (e *providerFailedError) Unwrap() []error {
	return e.errs
}

// IsProviderFailed asserts providerFailedError.
func IsProviderFailed(err error) bool {
	var target *providerFailedError
	return errors.As(err, &target)
}
