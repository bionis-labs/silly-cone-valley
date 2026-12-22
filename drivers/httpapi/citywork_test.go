package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCityWork_IsForTheSignedInOwnerAndAKnownProject(t *testing.T) {
	h := start(t)

	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/city-work?project=town", "", nil).StatusCode)

	h.login(t)
	require.Equal(t, http.StatusNotFound, h.do(t, http.MethodGet, "/api/v1/snapshot/city-work?project=town", "", nil).StatusCode)
}
