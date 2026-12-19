package backend

import "errors"

// HarnessChangedLineError is a line of a provider's stream that could not be
// decoded after the harness's own secret masking had changed it
// (execution.Output.Masked). The provider may well have written a line that
// decodes, and the harness broke it, so an invocation that fails on it failed
// because of the harness rather than the provider. The orchestrator records
// such a stop as the harness's (HarnessChangedLine).
type HarnessChangedLineError struct {
	// Line is the line's position in the stream, the first line being 1.
	Line int
	Err  error
}

func (e HarnessChangedLineError) Error() string {
	return "the harness's secret masking changed this line before it was read: " + e.Err.Error()
}

func (e HarnessChangedLineError) Unwrap() error { return e.Err }

// HarnessChangedLine reports an error caused by a stream line the harness's
// masking changed, anywhere in err's chain.
func HarnessChangedLine(err error) bool {
	var changed HarnessChangedLineError
	return errors.As(err, &changed)
}
