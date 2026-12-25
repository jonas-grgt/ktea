package sradmin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/riferrei/srclient"
)

// requestTimeout bounds a request to the Schema Registry, the http client has no timeout of its own.
const requestTimeout = 15 * time.Second

// maxErrorBody is how much of a response is read to find out why a request failed.
const maxErrorBody = 64 << 10

// maxErrorMessage is how much of an unexpected response is shown to the user.
const maxErrorMessage = 300

// ErrKind tells the UI what went wrong without it having to match on error texts.
type ErrKind int

const (
	ErrOther ErrKind = iota
	ErrUnreachable
	ErrTimeout
	ErrAuth
	ErrForbidden
	ErrSubjectNotFound
	// ErrVersionNotFound is what a subject without live versions, e.g. soft deleted, answers.
	ErrVersionNotFound
	ErrInvalidSchema
	// ErrIncompatible is a registration the registry refused for its compatibility.
	ErrIncompatible
	ErrReadOnly
)

// Codes of the Schema Registry's error_code that are acted upon.
const (
	codeSubjectNotFound    = 40401
	codeVersionNotFound    = 40402
	codeSubjectSoftDeleted = 40404
	codeForbidden          = 40301
	codeInvalidSchema      = 42201
	codeOperationNotPermit = 42205
)

// RegistryError is a failed request to the Schema Registry.
type RegistryError struct {
	Kind ErrKind
	// Status is the HTTP status, 0 when the registry did not answer.
	Status int
	// Code is the registry's error_code, 0 when it gave none.
	Code    int
	Message string
	// URL is the registry that was asked, shown when it is unreachable.
	URL string
	// Cause is the transport error, if any.
	Cause error
}

func (e *RegistryError) Error() string {
	switch e.Kind {
	case ErrUnreachable:
		return fmt.Sprintf("Schema Registry unreachable at %s: %s", e.URL, e.Message)
	case ErrTimeout:
		return fmt.Sprintf("Schema Registry at %s timed out", e.URL)
	case ErrAuth:
		return "authentication failed, check the username and password of the schema registry"
	case ErrForbidden:
		return "not authorised: " + e.Message
	case ErrReadOnly:
		return "the schema registry or subject is read only: " + e.Message
	case ErrInvalidSchema:
		return "invalid schema: " + e.Message
	case ErrIncompatible:
		return "incompatible schema: " + e.Message
	case ErrSubjectNotFound:
		return "subject not found: " + e.Message
	case ErrVersionNotFound:
		return "version not found: " + e.Message
	}
	if e.Status != 0 {
		text := fmt.Sprintf("Schema Registry returned %d (%s)", e.Status, strings.ToLower(http.StatusText(e.Status)))
		if e.Message != "" {
			text += ": " + e.Message
		}
		return text
	}
	return e.Message
}

func (e *RegistryError) Unwrap() error {
	return e.Cause
}

// KindOf returns the kind of err, ErrOther when it is not a RegistryError.
func KindOf(err error) ErrKind {
	var re *RegistryError
	if errors.As(err, &re) {
		return re.Kind
	}
	return ErrOther
}

// IsKind reports whether err is a RegistryError of the kind.
func IsKind(err error, kind ErrKind) bool {
	var re *RegistryError
	return errors.As(err, &re) && re.Kind == kind
}

func kindOf(status, code int) ErrKind {
	switch {
	case code == codeSubjectNotFound:
		return ErrSubjectNotFound
	case code == codeVersionNotFound || code == codeSubjectSoftDeleted:
		return ErrVersionNotFound
	case status == http.StatusUnauthorized:
		return ErrAuth
	case status == http.StatusForbidden || code == codeForbidden:
		return ErrForbidden
	case code == codeOperationNotPermit:
		return ErrReadOnly
	case code == codeInvalidSchema:
		return ErrInvalidSchema
	case status == http.StatusConflict:
		return ErrIncompatible
	}
	return ErrOther
}

func newRegistryError(status, code int, message string) *RegistryError {
	// some registries append the stack trace of the failure to the first line
	message, _, _ = strings.Cut(strings.TrimSpace(message), "\n")
	message = truncate(message)
	return &RegistryError{Kind: kindOf(status, code), Status: status, Code: code, Message: message}
}

// errorFromResponse reads the registry's {"error_code":..,"message":..} of a failed response.
// What is not that, e.g. the HTML of a proxy, is not shown: only the status is.
func errorFromResponse(resp *http.Response) *RegistryError {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	var payload struct {
		Code    int    `json:"error_code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &payload) == nil && (payload.Code != 0 || payload.Message != "") {
		return newRegistryError(resp.StatusCode, payload.Code, payload.Message)
	}
	return newRegistryError(resp.StatusCode, 0, "")
}

// classifyError turns what a request to the registry at registryURL failed with into a RegistryError.
// Cancellation is returned as is, it is not a failure to report.
func classifyError(registryURL string, err error) error {
	if err == nil {
		return nil
	}
	var re *RegistryError
	if errors.As(err, &re) {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	var srErr srclient.Error
	if errors.As(err, &srErr) {
		return newRegistryError(statusOfCode(srErr.Code), srErr.Code, srErr.Message)
	}
	// srclient reports a response that is not the registry's JSON by its status line
	if m := statusLine.FindStringSubmatch(err.Error()); m != nil {
		status, _ := strconv.Atoi(m[1])
		return newRegistryError(status, 0, "")
	}
	var timeout interface{ Timeout() bool }
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()) {
		return &RegistryError{Kind: ErrTimeout, URL: registryURL, Cause: err}
	}
	var urlErr *url.Error
	var netErr net.Error
	if errors.As(err, &urlErr) || errors.As(err, &netErr) {
		reason := err.Error()
		if urlErr != nil {
			reason = urlErr.Err.Error()
		}
		return &RegistryError{Kind: ErrUnreachable, URL: registryURL, Message: truncate(reason), Cause: err}
	}
	return &RegistryError{Kind: ErrOther, Message: truncate(err.Error()), Cause: err}
}

var statusLine = regexp.MustCompile(`^(\d{3}) [A-Za-z ]+$`)

// statusOfCode returns the HTTP status of an error_code: the registry's codes are the status followed by two digits.
func statusOfCode(code int) int {
	if code >= 1000 {
		return code / 100
	}
	return code
}

func truncate(text string) string {
	if len(text) <= maxErrorMessage {
		return text
	}
	return strings.ToValidUTF8(text[:maxErrorMessage], "") + "..."
}

// recovered turns the value of a recovered panic into an error.
func recovered(r any) error {
	return fmt.Errorf("internal error: %v", r)
}
