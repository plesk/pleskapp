// Copyright 1999-2026. WebPros International GmbH.

package json

import (
	"errors"
	"net/http"

	"github.com/go-resty/resty/v2"
	"github.com/plesk/pleskapp/plesk/internal/api"
	"github.com/plesk/pleskapp/plesk/internal/locales"
)

type createAPIKeyRequest struct {
	IP          string `json:"ip"`
	Login       string `json:"login"`
	Description string `json:"description"`
}

type createAPIKeyResponse struct {
	Key string `json:"key"`
}

type Auth struct {
	client *resty.Client
}

func NewAuth(c *resty.Client) Auth {
	return Auth{
		client: c,
	}
}

func (j Auth) GetAPIKey(a api.Auth) (string, error) {
	res, err := j.client.R().
		SetBody(createAPIKeyRequest{
			IP:          "",
			Login:       "admin",
			Description: "PleskApp API key",
		}).
		SetResult(&createAPIKeyResponse{}).
		SetError(&jsonError{}).
		Post("/api/v2/auth/keys")
	if err != nil {
		return "", err
	}

	if res.StatusCode() == http.StatusForbidden {
		return "", authError{server: j.client.BaseURL, needReauth: false}
	}
	if !res.IsSuccess() {
		r := res.Error().(*jsonError)
		return "", errors.New(locales.L.Get("api.errors.auth.cli.failed", r.Code, r.Message))
	}

	return res.Result().(*createAPIKeyResponse).Key, nil
}

func (j Auth) GetLoginLink(auth api.Auth) (string, error) {
	r, err := callCli(j.client, "admin", cliGateRequest{
		Params: []string{
			"--get-login-link",
		},
		Env: map[string]string{},
	})

	return authCliStdout(r, err)
}

func authCliStdout(r cliGateResponce, err error) (string, error) {
	if gateErr, ok := errors.AsType[cliGateError](err); ok {
		return "", errors.New(locales.L.Get("api.errors.auth.failed", gateErr.reply.Stderr))
	}
	if err != nil {
		return "", err
	}

	return r.Stdout, nil
}

func (j Auth) RemoveAPIKey(auth api.Auth) (string, error) {
	key := auth.GetAPIKey()
	res, err := j.client.R().
		SetError(&jsonError{}).
		Delete("/api/v2/auth/keys/" + *key)

	if err != nil {
		return "", err
	}

	if res.IsError() {
		var r = res.Error().(*jsonError)
		return "", jsonErrorToError(*r)
	}

	return string(res.Body()), nil
}
