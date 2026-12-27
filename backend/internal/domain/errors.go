package domain

// Error is an expected failure. The presentation layer turns Kind into a status code.
type Error struct {
	Kind Kind
	Code string
}

type Kind int

const (
	KindUnknown Kind = iota
	Invalid
	NotFound
	Conflict
	Unprocessable
	TooMany
)

func (e *Error) Error() string { return "domain: " + e.Code }

// IsExpected marks the error as a normal answer rather than a fault.
func (e *Error) IsExpected() bool { return true }

var (
	ErrInvalidRequest       = &Error{Kind: Invalid, Code: "invalid_request"}
	ErrNotFound             = &Error{Kind: NotFound, Code: "not_found"}
	ErrGenerationInProgress = &Error{Kind: Conflict, Code: "generation_in_progress"}
	ErrStaleVersion         = &Error{Kind: Conflict, Code: "stale_version"}
	ErrAlreadyLaunched      = &Error{Kind: Conflict, Code: "already_launched"}
	ErrNotEditable          = &Error{Kind: Conflict, Code: "not_editable"}
	ErrChannelStateChanged  = &Error{Kind: Conflict, Code: "channel_state_changed"}
	ErrInvalidKey           = &Error{Kind: Conflict, Code: "invalid_key"}
	ErrNotLaunchable        = &Error{Kind: Unprocessable, Code: "not_launchable"}
	ErrTooManyStreams       = &Error{Kind: TooMany, Code: "rate_limited"}
	ErrTestModeExampleOnly  = &Error{Kind: Unprocessable, Code: "test_mode_example_only"}
)
