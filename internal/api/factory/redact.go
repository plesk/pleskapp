// Copyright 1999-2026. WebPros International GmbH.

package factory

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/go-resty/resty/v2"
)

const removed = "(removed)"

const secretKeyPath = "/api/v2/cli/secret_key/call"

var secretHeaders = []string{"X-API-Key", "Authorization"}

const jsonString = `"(?:[^"\\]|\\.)*"`

var (
	passwordField  = regexp.MustCompile(`(?i)("(?:password|ftp_password|passwd|PSA_PASSWORD)"\s*:\s*)` + jsonString)
	keyPath        = regexp.MustCompile(`(/api/v2/auth/keys/)[^\s/?"]+`)
	stdoutField    = regexp.MustCompile(`("stdout"\s*:\s*)` + jsonString)
	serverPwdParam = regexp.MustCompile(`"(--?server-pwd=)(?:[^"\\]|\\.)*"`)
	passwdParam    = regexp.MustCompile(`("--?passwd"\s*,\s*)` + jsonString)
)

// hideSecrets makes the debug log of the client show "(removed)" in place of each secret.
func hideSecrets(c *resty.Client) *resty.Client {
	return c.
		SetLogger(newRedactingLogger()).
		OnRequestLog(func(l *resty.RequestLog) error {
			hideHeaders(l.Header)
			l.Body = hideBody(l.Body)
			return nil
		}).
		OnResponseLog(func(l *resty.ResponseLog) error {
			hideHeaders(l.Header)
			l.Body = hideBody(l.Body)
			return nil
		})
}

func hideHeaders(h http.Header) {
	for _, name := range secretHeaders {
		if len(h.Values(name)) > 0 {
			h.Set(name, removed)
		}
	}
}

// hideBody replaces the secrets in the text of a body. A body that the client holds as bytes
// is logged as one JSON string of base64 text, and the rules work on the decoded text.
func hideBody(body string) string {
	if text, ok := decodeBytesBody(body); ok {
		hidden := hideText(text)
		if hidden == text {
			return body
		}
		return `"` + base64.StdEncoding.EncodeToString([]byte(hidden)) + `"`
	}
	return hideText(body)
}

func decodeBytesBody(body string) (string, bool) {
	var encoded string
	if err := json.Unmarshal([]byte(body), &encoded); err != nil {
		return "", false
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", false
	}
	return string(raw), true
}

func hideText(body string) string {
	body = passwordField.ReplaceAllString(body, `${1}"`+removed+`"`)
	body = passwdParam.ReplaceAllString(body, `${1}"`+removed+`"`)
	return serverPwdParam.ReplaceAllString(body, `"${1}`+removed+`"`)
}

// redactingLogger writes the messages of the client to the standard error in the format of
// the default logger of resty, with the key of a key removal request hidden and the output of
// secret_key hidden. Resty gives the request and the reply of one call in one message.
type redactingLogger struct {
	out *log.Logger
}

func newRedactingLogger() redactingLogger {
	return redactingLogger{out: log.New(os.Stderr, "", log.Ldate|log.Lmicroseconds)}
}

func (l redactingLogger) print(level, format string, v ...any) {
	text := keyPath.ReplaceAllString(fmt.Sprintf(format, v...), `${1}`+removed)
	if strings.Contains(text, secretKeyPath) {
		text = stdoutField.ReplaceAllString(text, `${1}"`+removed+`"`)
	}
	l.out.Print(level + " RESTY " + text)
}

func (l redactingLogger) Errorf(format string, v ...any) { l.print("ERROR", format, v...) }
func (l redactingLogger) Warnf(format string, v ...any)  { l.print("WARN", format, v...) }
func (l redactingLogger) Debugf(format string, v ...any) { l.print("DEBUG", format, v...) }
