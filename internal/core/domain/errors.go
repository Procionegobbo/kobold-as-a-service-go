package domain

import "errors"

// Errors that an outgoing adapter may return. The core and the incoming
// adapters only ever check these sentinels with errors.Is, so they never
// depend on how a particular adapter fails.
var (
	// ErrGrammarUnavailable: the grammar for the language cannot be loaded.
	ErrGrammarUnavailable = errors.New("grammar could not be loaded")
	// ErrMalformedOutput: the generator produced something that is not a
	// complete kobold sheet.
	ErrMalformedOutput = errors.New("generated output is not a valid kobold")
)
