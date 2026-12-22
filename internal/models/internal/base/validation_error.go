package base

import (
	"errors"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// ValidationError locates a problem relative to the outer project root.
// Pointer is a JSON Pointer within Path, or empty for a file-level problem.
type ValidationError struct {
	Path    string `json:"path"`
	Pointer string `json:"pointer,omitempty"`
	Message string `json:"message"`
}

func (d ValidationError) Error() string {
	location := d.Path
	if d.Pointer != "" {
		location += "#" + d.Pointer
	}
	return location + ": " + d.Message
}

func Problem(file, pointer, format string, args ...any) ValidationError {
	return ValidationError{file, pointer, fmt.Sprintf(format, args...)}
}

func schemaProblems(file string, err error) error {
	var validation *jsonschema.ValidationError
	if !errors.As(err, &validation) {
		return Problem(file, "", "%v", err)
	}
	var problems []error
	var visit func(jsonschema.OutputUnit)
	visit = func(unit jsonschema.OutputUnit) {
		if len(unit.Errors) == 0 && unit.Error != nil {
			problems = append(problems, ValidationError{file, unit.InstanceLocation, unit.Error.String()})
		}
		for _, child := range unit.Errors {
			visit(child)
		}
	}
	visit(*validation.DetailedOutput())
	if len(problems) == 0 {
		return Problem(file, "", "%v", err)
	}
	return errors.Join(problems...)
}
