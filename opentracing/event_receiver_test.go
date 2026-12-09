package opentracing

import (
	"errors"
	"fmt"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/gocraft/dbr/v2"
	"github.com/gocraft/dbr/v2/dialect"
	ot "github.com/opentracing/opentracing-go"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/require"
)

type diagnosticReceiver struct {
	dbr.NullEventReceiver
	EventReceiver
	unsafe bool
}

func (r diagnosticReceiver) UnsafeQueryDiagnostics() bool { return r.unsafe }

func TestQueryDiagnosticsSpans(t *testing.T) {
	previous := ot.GlobalTracer()
	defer ot.SetGlobalTracer(previous)
	for _, unsafe := range []bool{false, true} {
		t.Run(fmt.Sprint(unsafe), func(t *testing.T) {
			tracer := mocktracer.New()
			ot.SetGlobalTracer(tracer)
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			receiver := &diagnosticReceiver{unsafe: unsafe}
			sess := (&dbr.Connection{DB: db, Dialect: dialect.MySQL, EventReceiver: receiver}).NewSession(nil)
			original := errors.New("driver echoed sentinel-secret")
			mock.ExpectExec("DELETE FROM secrets WHERE value = 'sentinel-secret'").WillReturnError(original)
			_, err = sess.DeleteBySql("DELETE FROM secrets WHERE value = ?", "sentinel-secret").Exec()
			require.Same(t, original, err)
			spans := tracer.FinishedSpans()
			require.Len(t, spans, 1)
			statement := "DELETE FROM secrets WHERE value = ?"
			if unsafe {
				statement = "DELETE FROM secrets WHERE value = 'sentinel-secret'"
			}
			require.Equal(t, statement, spans[0].Tag("db.statement"))
			require.Equal(t, true, spans[0].Tag("error"))
			logs := fmt.Sprint(spans[0].Logs())
			if unsafe {
				require.Contains(t, logs, "sentinel-secret")
			} else {
				require.NotContains(t, logs, "sentinel-secret")
				require.Contains(t, logs, "redacted")
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
