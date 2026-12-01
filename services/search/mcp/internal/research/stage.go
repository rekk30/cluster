package research

import "errors"

// stagedError records which stage failed so tool results can name it without
// threading a progress object through every call.
type stagedError struct {
	stage string
	err   error
}

func (e *stagedError) Error() string { return e.err.Error() }
func (e *stagedError) Unwrap() error { return e.err }

// Staged annotates err with the stage that produced it.
func Staged(stage string, err error) error {
	if err == nil {
		return nil
	}
	return &stagedError{stage: stage, err: err}
}

// StageOf returns the innermost annotated stage, or "" when none was set.
func StageOf(err error) string {
	var staged *stagedError
	if errors.As(err, &staged) {
		return staged.stage
	}
	return ""
}
