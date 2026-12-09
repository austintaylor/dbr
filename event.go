package dbr

import (
	"context"
	"errors"
)

// EventReceiver gets events from dbr methods for logging purposes.
// Query SQL contains placeholders by default, not argument values. Query and
// transaction errors are redacted; the original error is returned to the caller.
type EventReceiver interface {
	Event(eventName string)
	EventKv(eventName string, kvs map[string]string)
	EventErr(eventName string, err error) error
	EventErrKv(eventName string, err error, kvs map[string]string) error
	Timing(eventName string, nanoseconds int64)
	TimingKv(eventName string, nanoseconds int64, kvs map[string]string)
}

// UnsafeQueryDiagnosticReceiver explicitly opts a receiver into legacy diagnostics:
// interpolated SQL, interpolation arguments, original errors, and receiver error
// replacement. These can contain secrets. Never enable this for ordinary telemetry.
type UnsafeQueryDiagnosticReceiver interface {
	UnsafeQueryDiagnostics() bool
}

func unsafeQueryDiagnostics(log EventReceiver) bool {
	receiver, ok := log.(UnsafeQueryDiagnosticReceiver)
	return ok && receiver.UnsafeQueryDiagnostics()
}

func diagnosticError(log EventReceiver, event string, err error, fields map[string]string) error {
	reported := err
	if !unsafeQueryDiagnostics(log) {
		// Do not retain or wrap err: receivers may inspect its concrete fields.
		reported = errors.New(event + ": error details redacted")
	}
	var result error
	if fields == nil {
		result = log.EventErr(event, reported)
	} else {
		result = log.EventErrKv(event, reported, fields)
	}
	if unsafeQueryDiagnostics(log) {
		return result
	}
	return err
}

func diagnosticSpanError(log EventReceiver, err error) error {
	if unsafeQueryDiagnostics(log) {
		return err
	}
	return errors.New("dbr: query error details redacted")
}

// TracingEventReceiver is an optional interface an EventReceiver type can implement
// to allow tracing instrumentation. Queries use the same placeholder SQL and
// redacted errors as EventReceiver unless unsafe diagnostics are enabled.
type TracingEventReceiver interface {
	SpanStart(ctx context.Context, eventName, query string) context.Context
	SpanError(ctx context.Context, err error)
	SpanFinish(ctx context.Context)
}

type kvs map[string]string

var nullReceiver = &NullEventReceiver{}

// NullEventReceiver is a sentinel EventReceiver.
// Use it if the caller doesn't supply one.
type NullEventReceiver struct{}

// Event receives a simple notification when various events occur.
func (n *NullEventReceiver) Event(eventName string) {}

// EventKv receives a notification when various events occur along with
// optional key/value data.
func (n *NullEventReceiver) EventKv(eventName string, kvs map[string]string) {}

// EventErr receives a notification of an error if one occurs.
func (n *NullEventReceiver) EventErr(eventName string, err error) error { return err }

// EventErrKv receives a notification of an error if one occurs along with
// optional key/value data.
func (n *NullEventReceiver) EventErrKv(eventName string, err error, kvs map[string]string) error {
	return err
}

// Timing receives the time an event took to happen.
func (n *NullEventReceiver) Timing(eventName string, nanoseconds int64) {}

// TimingKv receives the time an event took to happen along with optional key/value data.
func (n *NullEventReceiver) TimingKv(eventName string, nanoseconds int64, kvs map[string]string) {}
