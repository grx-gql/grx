package exec

import (
	"fmt"

	"github.com/grx-gql/grx/core"
)

// validationError is a graphql-js-style validation failure with source location.
type validationError struct {
	message       string
	selectionHint string
	locations     []core.Location
}

func (e validationError) Error() string {
	if e.selectionHint == "" {
		return e.message
	}
	return e.message + ` Did you mean "` + e.selectionHint + ` { ... }"?`
}

func (e validationError) GraphQLLocations() []core.Location { return e.locations }

func newValidationError(loc core.Location, format string, args ...any) validationError {
	return validationError{
		message:   fmt.Sprintf(format, args...),
		locations: []core.Location{loc},
	}
}

func validationResponse(errs []validationError) core.Response {
	out := make([]core.Error, len(errs))
	for i := range errs {
		out[i] = core.NewValidationError(&errs[i])
	}
	return core.Response{Errors: out}
}
