// Copyright 1999-2026. WebPros International GmbH.

package factory

import (
	"encoding/base64"
	stdjson "encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/plesk/pleskapp/plesk/internal/api/json"
	"github.com/plesk/pleskapp/plesk/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var base64String = regexp.MustCompile(`"([A-Za-z0-9+/=]{16,})"`)

type fakeAuth struct {
	address string
	port    string
	key     *string
	login   *string
	pass    *string
}

func (a fakeAuth) GetAddress() string   { return a.address }
func (a fakeAuth) GetPort() string      { return a.port }
func (a fakeAuth) GetIgnoreSsl() bool   { return true }
func (a fakeAuth) GetIsWindows() bool   { return false }
func (a fakeAuth) GetAPIKey() *string   { return a.key }
func (a fakeAuth) GetLogin() *string    { return a.login }
func (a fakeAuth) GetPassword() *string { return a.pass }

// verboseLog switches on the debug log for the clients that the test builds afterwards. It returns a reader of the log.
func verboseLog(t *testing.T) func() string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stderr")
	require.NoError(t, err)

	stderr := os.Stderr
	os.Stderr = f
	log.SetOutput(f)
	t.Cleanup(func() {
		os.Stderr = stderr
		log.SetOutput(io.Discard)
		_ = f.Close()
	})

	return func() string {
		text, err := os.ReadFile(f.Name())
		require.NoError(t, err)
		return string(text)
	}
}

type seenRequest struct {
	header http.Header
	body   string
}

func startServer(t *testing.T, replies map[string]string) (fakeAuth, func() []seenRequest) {
	t.Helper()
	var mu sync.Mutex
	var seen []seenRequest
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, seenRequest{header: r.Header.Clone(), body: string(body)})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-API-Key", "reply-key-5d2")
		w.Header().Set("Authorization", "Bearer reply-token-5d2")
		_, _ = w.Write([]byte(replies[r.URL.Path]))
	}))
	t.Cleanup(s.Close)

	host, port, found := strings.Cut(strings.TrimPrefix(s.URL, "https://"), ":")
	require.True(t, found)
	return fakeAuth{address: host, port: port}, func() []seenRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]seenRequest(nil), seen...)
	}
}

func str(s string) *string { return &s }

func TestVerboseLogHidesAPIKey(t *testing.T) {
	logText := verboseLog(t)
	a, seen := startServer(t, map[string]string{"/api/v2/domains": `[]`})
	a.key = str("key-9f3a")

	_, err := buildClient(a).R().Get("/api/v2/domains")
	require.NoError(t, err)

	assert.NotContains(t, logText(), "key-9f3a")
	assert.Contains(t, logText(), "X-Api-Key")
	assert.Contains(t, logText(), "(removed)")
	assert.Equal(t, "key-9f3a", seen()[0].header.Get("X-API-Key"))
}

func TestVerboseLogHidesBasicAuth(t *testing.T) {
	logText := verboseLog(t)
	a, seen := startServer(t, map[string]string{"/api/v2/auth/keys": `{}`})
	a.login = str("admin")
	a.pass = str("pa55-w0rd")

	_, err := buildClient(a).R().Post("/api/v2/auth/keys")
	require.NoError(t, err)

	// base64 of "admin:pa55-w0rd"
	assert.NotContains(t, logText(), "YWRtaW46cGE1NS13MHJk")
	assert.NotContains(t, logText(), "pa55-w0rd")
	assert.Equal(t, "Basic YWRtaW46cGE1NS13MHJk", seen()[0].header.Get("Authorization"))
}

func TestVerboseLogHidesPasswordFields(t *testing.T) {
	logText := verboseLog(t)
	a, seen := startServer(t, map[string]string{"/api/v2/domains": `{"name":"example.test"}`})
	a.key = str("k")

	body := `{"name":"example.test","hosting_settings":{"ftp_password":"ftp-s3\"tail1"},"password":"pw-s3\\\"tail2","Passwd":"pd-s3cret"}`
	_, err := buildClient(a).R().SetBody(body).Post("/api/v2/domains")
	require.NoError(t, err)

	for _, secret := range []string{"tail1", "tail2", "pd-s3cret"} {
		assert.NotContains(t, logText(), secret)
	}
	assert.Contains(t, logText(), `"ftp_password": "(removed)"`)
	assert.Contains(t, logText(), `"password": "(removed)"`)
	assert.Contains(t, logText(), "example.test")
	assert.Equal(t, body, seen()[0].body)
}

func TestVerboseLogHidesCliGateSecrets(t *testing.T) {
	logText := verboseLog(t)
	a, seen := startServer(t, map[string]string{"/api/v2/cli/dbbackup/call": `{"code":0}`})
	a.key = str("k")

	body := `{"params":["--restore","-server=localhost","-server-pwd=db-s3\"tail3","--server-pwd=db2-s3\\\"tail4","-passwd","rs-s3\"tail5","-database=shop"],"env":{"PSA_PASSWORD":"env-s3\\\"tail6"}}`
	_, err := buildClient(a).R().SetBody(body).Post("/api/v2/cli/dbbackup/call")
	require.NoError(t, err)

	for _, secret := range []string{"tail3", "tail4", "tail5", "tail6"} {
		assert.NotContains(t, logText(), secret)
	}
	assert.Contains(t, logText(), "-server-pwd=(removed)")
	assert.Contains(t, logText(), `"-passwd",`)
	assert.Contains(t, logText(), "-database=shop")
	assert.Equal(t, body, seen()[0].body)
}

func TestVerboseLogHidesSecretKeyReply(t *testing.T) {
	logText := verboseLog(t)
	a, _ := startServer(t, map[string]string{
		"/api/v2/cli/secret_key/call": `{"code":0,"stdout":"new-key-77c1\n","stderr":""}`,
		"/api/v2/cli/admin/call":      `{"code":0,"stdout":"public-output","stderr":""}`,
	})
	a.key = str("k")

	c := buildClient(a)
	_, err := c.R().SetBody(`{"params":["--create"]}`).Post("/api/v2/cli/secret_key/call")
	require.NoError(t, err)
	assert.NotContains(t, logText(), "new-key-77c1")
	assert.Contains(t, logText(), `"stdout": "(removed)"`)

	before := len(logText())
	_, err = c.R().SetBody(`{"params":["--x"]}`).Post("/api/v2/cli/admin/call")
	require.NoError(t, err)
	assert.Contains(t, logText()[before:], "public-output")
}

func TestVerboseLogHidesPasswordFieldInReply(t *testing.T) {
	logText := verboseLog(t)
	a, _ := startServer(t, map[string]string{
		"/json":  `{"login":"u1","password":"reply-s3cret"}`,
		"/plain": `note "password": "plain-s3cret" end`,
	})
	a.key = str("k")

	c := buildClient(a)
	_, err := c.R().Get("/json")
	require.NoError(t, err)
	_, err = c.R().Get("/plain")
	require.NoError(t, err)

	assert.NotContains(t, logText(), "reply-s3cret")
	assert.NotContains(t, logText(), "plain-s3cret")
	assert.Contains(t, logText(), `"login": "u1"`)
	assert.Contains(t, logText(), `note "password": "(removed)" end`)
}

func TestVerboseLogHidesSecretHeadersOfReply(t *testing.T) {
	logText := verboseLog(t)
	a, _ := startServer(t, map[string]string{"/api/v2/domains": `[]`})
	a.key = str("k")

	_, err := buildClient(a).R().Get("/api/v2/domains")
	require.NoError(t, err)

	assert.NotContains(t, logText(), "reply-key-5d2")
	assert.NotContains(t, logText(), "reply-token-5d2")
}

func TestVerboseLogHidesPasswordsOfByteBodies(t *testing.T) {
	logText := verboseLog(t)
	a, seen := startServer(t, map[string]string{})
	a.key = str("k")
	c := buildClient(a)

	_, _ = json.NewFTP(c).CreateFtpUser("example.test", types.FtpUser{Login: "u1", Password: "ftp-s3\"tail1"})
	_ = json.NewFTP(c).UpdateFtpUser("example.test", "u1", types.FtpUser{Login: "u1", Password: "ftp-s3\"tail2"})
	_, _ = json.NewDomains(c).CreateDomain("example.test", types.ServerIPAddresses{IPv4: []string{"192.0.2.1"}})
	_, _ = json.NewDatabases(c).CreateDatabaseUser(types.Database{ID: 7}, types.NewDatabaseUser{Login: "dbu", Password: "db-s3\"tail3"})

	requests := seen()
	require.GreaterOrEqual(t, len(requests), 4)
	assert.Contains(t, requests[0].body, "ftp-s3")
	for _, secret := range []string{"tail1", "tail2", "tail3", "ftp-s3", "db-s3"} {
		assert.NotContains(t, decodedLog(t, logText()), secret)
	}
	var created struct {
		HostingSettings struct {
			FtpPassword string `json:"ftp_password"`
		} `json:"hosting_settings"`
	}
	require.NoError(t, stdjson.Unmarshal([]byte(requests[2].body), &created))
	require.NotEmpty(t, created.HostingSettings.FtpPassword)
	assert.NotContains(t, decodedLog(t, logText()), created.HostingSettings.FtpPassword)
	assert.Contains(t, decodedLog(t, logText()), "example.test")
}

// decodedLog adds the decoded text of each base64 JSON string of the log to the log.
func decodedLog(t *testing.T, text string) string {
	t.Helper()
	out := text
	for _, m := range base64String.FindAllStringSubmatch(text, -1) {
		raw, err := base64.StdEncoding.DecodeString(m[1])
		if err == nil {
			out += "\n" + string(raw)
		}
	}
	return out
}

func TestRedactingLoggerWritesLevelAndPrefix(t *testing.T) {
	logText := verboseLog(t)
	a, _ := startServer(t, map[string]string{"/api/v2/domains": `[]`})
	a.key = str("k")

	_, err := buildClient(a).R().Get("/api/v2/domains")
	require.NoError(t, err)
	assert.Contains(t, logText(), "DEBUG RESTY ")

	l := newRedactingLogger()
	l.Errorf("failed %s", "one")
	l.Warnf("careful %s", "two")
	assert.Contains(t, logText(), "ERROR RESTY failed one")
	assert.Contains(t, logText(), "WARN RESTY careful two")
}

func TestVerboseLogHidesKeyInRemovalPath(t *testing.T) {
	logText := verboseLog(t)
	a, seen := startServer(t, map[string]string{})
	a.key = str("key-9f3a")

	_, _ = json.NewAuth(buildClient(a)).RemoveAPIKey(a)

	assert.NotContains(t, logText(), "key-9f3a")
	assert.Contains(t, logText(), "DELETE  /api/v2/auth/keys/(removed)  HTTP/1.1")
	require.Len(t, seen(), 1)
}

func TestVerboseLogHidesSecretKeyReplyOfParallelRequests(t *testing.T) {
	logText := verboseLog(t)
	a, _ := startServer(t, map[string]string{
		"/api/v2/cli/secret_key/call": `{"code":0,"stdout":"new-key-77c1\n","stderr":""}`,
		"/api/v2/cli/admin/call":      `{"code":0,"stdout":"public-output","stderr":""}`,
	})
	a.key = str("k")
	c := buildClient(a)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		path := "/api/v2/cli/admin/call"
		if i%2 == 0 {
			path = "/api/v2/cli/secret_key/call"
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.R().SetBody(`{"params":["--x"]}`).Post(path)
		}()
	}
	wg.Wait()

	assert.NotContains(t, logText(), "new-key-77c1")
	assert.Contains(t, logText(), "public-output")
}
