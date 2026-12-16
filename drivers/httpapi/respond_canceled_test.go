package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFail_ACancelledRequestEndsQuietlyWithNoLogLineAndNoAnswer(t *testing.T) {
	var logged bytes.Buffer
	s := &Server{opts: Options{Logger: slog.New(slog.NewTextHandler(&logged, nil))}}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/snapshot/board", nil)

	s.fail(recorder, request, fmt.Errorf("compare: %w", context.Canceled))

	require.Empty(t, logged.String(), "a client that went away is not an engine error")
	require.Empty(t, recorder.Body.String())
	require.Equal(t, http.StatusOK, recorder.Code, "nothing was written, so the recorder keeps its default")
}

func TestFail_AnUnknownErrorIsStillLoggedAndAnswered500(t *testing.T) {
	var logged bytes.Buffer
	s := &Server{opts: Options{Logger: slog.New(slog.NewTextHandler(&logged, nil))}}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/snapshot/board", nil)

	s.fail(recorder, request, errors.New("the disk is on fire"))

	require.Contains(t, logged.String(), "request failed")
	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}
