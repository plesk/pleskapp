// Copyright 1999-2026. WebPros International GmbH.

package json

import (
	"net/http"
	"testing"

	"github.com/go-resty/resty/v2"
	"github.com/plesk/pleskapp/plesk/internal/locales"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	keysPath  = "/api/v2/auth/keys"
	adminPath = "/api/v2/cli/admin/call"
)

func TestGetAPIKeyGivesTheCreatedKey(t *testing.T) {
	s, c := startServer(t, map[string]reply{
		keysPath: jsonReply(http.StatusCreated, `{"key":"the-new-key"}`),
	})

	key, err := NewAuth(c).GetAPIKey(nil)

	require.NoError(t, err)
	assert.Equal(t, "the-new-key", key)
	r := s.onlyRequest(t)
	assert.Equal(t, http.MethodPost, r.Method)
	assert.Equal(t, keysPath, r.Path)
	assert.JSONEq(t, `{"ip":"","login":"admin","description":"PleskApp API key"}`, string(r.Body))
}

func TestGetAPIKeyErrors(t *testing.T) {
	t.Run("HTTP 403", func(t *testing.T) {
		_, c := startServer(t, map[string]reply{keysPath: readReply(t, "forbidden.json")})
		_, err := NewAuth(c).GetAPIKey(nil)
		assert.Equal(t, authError{server: c.BaseURL, needReauth: false}, err)
	})
	t.Run("another error status", func(t *testing.T) {
		_, c := startServer(t, map[string]reply{keysPath: valueReply(t, http.StatusBadRequest, errorReplyError)})
		_, err := NewAuth(c).GetAPIKey(nil)
		assert.EqualError(t, err, locales.L.Get("api.errors.auth.cli.failed", errorReplyError.Code, errorReplyError.Message))
	})
}

func TestGetLoginLinkGivesTheStdoutOfTheCliGate(t *testing.T) {
	link := "https://plesk.example.com:8443/login?secret=abc\n"
	s, c := startServer(t, map[string]reply{
		adminPath: jsonReply(http.StatusOK, `{"code":0,"stdout":"https://plesk.example.com:8443/login?secret=abc\n","stderr":""}`),
	})

	got, err := NewAuth(c).GetLoginLink(nil)

	require.NoError(t, err)
	assert.Equal(t, link, got)
	checkCliGateRequest(t, s, adminPath, cliGateCall{
		Params: []string{"--get-login-link"},
		Env:    map[string]string{},
	})
}

func TestGetLoginLinkErrors(t *testing.T) {
	checkErrors(t, adminPath, func(c *resty.Client) error {
		_, err := NewAuth(c).GetLoginLink(nil)
		return err
	}, errorCases{
		needReauth:    true,
		statusError:   locales.L.Get("api.errors.failed.request", errorReplyError.Code, errorReplyError.Message, errorReplyError.Errors),
		cliGateFailed: locales.L.Get("api.errors.auth.failed", cliGateFailure.Stderr),
	})
}
