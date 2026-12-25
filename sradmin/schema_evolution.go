package sradmin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/jonas-grgt/ktea/async"
	"github.com/riferrei/srclient"
)

// MaxSchemaSize is the largest schema, in bytes, that is sent to the registry to be checked or registered.
const MaxSchemaSize = 1 << 20

const registryContentType = "application/vnd.schemaregistry.v1+json"

// maxResponseSize is how much of a response is read.
const maxResponseSize = 32 << 20

// Compatibility levels and modes that change how an evolution is presented.
const (
	CompatibilityNone = "NONE"
	ModeReadOnly      = "READONLY"
	ModeReadOnlyOver  = "READONLY_OVERRIDE"
	ModeImport        = "IMPORT"
)

// Where the effective compatibility level of an EvolutionCheck was set.
const (
	LevelFromSubject = "subject"
	LevelFromGlobal  = "global"
)

// EvolutionRequest is the schema a user wants to register as the next version of a subject.
type EvolutionRequest struct {
	Subject string
	// Schema is the candidate, as typed.
	Schema string
	// Type is the type of the schema of a new subject, Avro when empty.
	// The type of an existing subject is the one of its latest version.
	Type string
	// Previewed says the user saw a check of the candidate against the base BaseVersion with BaseID,
	// 0 and "" when that was a new subject. The check then reports whether the latest version still is that base.
	Previewed   bool
	BaseVersion int
	BaseID      string
}

// EvolutionCheck is what the registry says about a candidate schema.
type EvolutionCheck struct {
	Subject string
	// Base is the latest version of the subject at the time of the check, nil for a subject without versions.
	Base      *Schema
	Candidate string
	// Type is the schema type, the one of Base for an existing subject.
	Type string
	// Level is the effective compatibility level, empty when it could not be found out.
	Level       string
	LevelSource string
	// Mode is READWRITE, READONLY, ..., empty when it could not be found out.
	Mode string
	// Compatible is only meaningful when CompatibilityKnown.
	Compatible         bool
	CompatibilityKnown bool
	// CompatibilityUnsupported is set when the registry has no compatibility endpoint.
	CompatibilityUnsupported bool
	// Messages are the reasons of an incompatibility, not every registry gives them.
	Messages []string
	// NewSubject is a subject without versions, there is nothing to be compatible with.
	NewSubject bool
	// SoftDeleted is a new subject of which all versions were soft deleted.
	SoftDeleted bool
	// BaseMoved is set when the latest version is not the base the request was previewed against.
	BaseMoved bool
}

// SchemaEvolver checks and registers new versions of a subject.
type SchemaEvolver interface {
	// CheckEvolution returns an EvolutionCheckStartedMsg.
	CheckEvolution(req EvolutionRequest) tea.Msg
	// EvolveSchema registers the schema, unless the latest version is not the previewed base anymore.
	// It returns a SchemaEvolutionStartedMsg.
	EvolveSchema(req EvolutionRequest) tea.Msg
}

// EvolutionCheckStartedMsg is a running check.
type EvolutionCheckStartedMsg struct {
	result chan evolutionCheckOutcome
	// Cancel stops the check, it completes with context.Canceled.
	Cancel context.CancelFunc
	// ReqID is set by the page that requested the check, and copied into its result.
	ReqID async.ReqID
}

type evolutionCheckOutcome struct {
	check *EvolutionCheck
	err   error
}

type EvolutionCheckedMsg struct {
	Check EvolutionCheck
	ReqID async.ReqID
}

type EvolutionCheckErrMsg struct {
	Err   error
	ReqID async.ReqID
}

// NewEvolutionCheckStarted returns a check that completed with check, or with err when that is not nil.
func NewEvolutionCheckStarted(check EvolutionCheck, err error) EvolutionCheckStartedMsg {
	result := make(chan evolutionCheckOutcome, 1)
	result <- evolutionCheckOutcome{check: &check, err: err}
	return EvolutionCheckStartedMsg{result: result, Cancel: func() {}}
}

func (m *EvolutionCheckStartedMsg) AwaitCompletion() tea.Msg {
	outcome := <-m.result
	if outcome.err != nil {
		return EvolutionCheckErrMsg{Err: outcome.err, ReqID: m.ReqID}
	}
	return EvolutionCheckedMsg{Check: *outcome.check, ReqID: m.ReqID}
}

// SchemaEvolutionStartedMsg is a running registration.
type SchemaEvolutionStartedMsg struct {
	result chan tea.Msg
	// ReqID is set by the page that requested the registration, and copied into its result.
	ReqID async.ReqID
}

// SchemaEvolvedMsg is a schema that got registered.
type SchemaEvolvedMsg struct {
	Subject string
	Id      int
	// Version is the version of the schema, 0 when the registry could not tell.
	Version int
	// Recovered is set when the registry did not answer the registration, but turned out to have stored it.
	Recovered bool
	ReqID     async.ReqID
}

// SchemaEvolutionBaseMovedMsg is returned instead of registering when the latest version is not
// the base the user previewed. Nothing was registered, Check is of the candidate against the new latest version.
type SchemaEvolutionBaseMovedMsg struct {
	Check EvolutionCheck
	ReqID async.ReqID
}

// SchemaEvolutionErrMsg is a failed registration. When the registration timed out, it is not known
// whether the registry stored the schema if MaybeRegistered is set.
type SchemaEvolutionErrMsg struct {
	Err             error
	MaybeRegistered bool
	ReqID           async.ReqID
}

// NewSchemaEvolutionStarted returns a registration that completed with result,
// one of the messages a registration can complete with.
func NewSchemaEvolutionStarted(result tea.Msg) SchemaEvolutionStartedMsg {
	c := make(chan tea.Msg, 1)
	c <- result
	return SchemaEvolutionStartedMsg{result: c}
}

func (m *SchemaEvolutionStartedMsg) AwaitCompletion() tea.Msg {
	switch msg := (<-m.result).(type) {
	case SchemaEvolvedMsg:
		msg.ReqID = m.ReqID
		return msg
	case SchemaEvolutionBaseMovedMsg:
		msg.ReqID = m.ReqID
		return msg
	case SchemaEvolutionErrMsg:
		msg.ReqID = m.ReqID
		return msg
	default:
		return msg
	}
}

func (s *DefaultSrClient) CheckEvolution(req EvolutionRequest) tea.Msg {
	ctx, cancel := context.WithCancel(context.Background())
	// buffered, so the goroutine ends also when nobody awaits its result
	result := make(chan evolutionCheckOutcome, 1)

	go func() {
		defer cancel()
		defer func() {
			if r := recover(); r != nil {
				result <- evolutionCheckOutcome{err: recovered(r)}
			}
		}()
		maybeIntroduceLatency()
		check, err := s.check(ctx, req)
		result <- evolutionCheckOutcome{check: check, err: err}
	}()

	return EvolutionCheckStartedMsg{result: result, Cancel: cancel}
}

func (s *DefaultSrClient) EvolveSchema(req EvolutionRequest) tea.Msg {
	result := make(chan tea.Msg, 1)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				result <- SchemaEvolutionErrMsg{Err: recovered(r)}
			}
		}()
		maybeIntroduceLatency()
		result <- s.evolve(context.Background(), req)
	}()

	return SchemaEvolutionStartedMsg{result: result}
}

// latestVersion is the response of GET /subjects/{subject}/versions/latest.
type latestVersion struct {
	Subject    string               `json:"subject"`
	Id         int                  `json:"id"`
	Version    int                  `json:"version"`
	SchemaType string               `json:"schemaType"`
	Schema     string               `json:"schema"`
	References []srclient.Reference `json:"references"`
}

func (l latestVersion) schema() Schema {
	schemaType := l.SchemaType
	if schemaType == "" {
		schemaType = SchemaTypeAvro
	}
	return Schema{Id: strconv.Itoa(l.Id), Value: l.Schema, Version: l.Version, Type: schemaType}
}

// check asks the registry about the candidate: the latest version, the level and mode, and the compatibility.
func (s *DefaultSrClient) check(ctx context.Context, req EvolutionRequest) (*EvolutionCheck, error) {
	if err := validateText(req.Schema); err != nil {
		return nil, err
	}

	var level, levelSource, mode string
	var levelPanic, modePanic any
	var wg sync.WaitGroup
	wg.Go(func() {
		defer func() { levelPanic = recover() }()
		level, levelSource = s.effectiveLevel(ctx, req.Subject)
	})
	wg.Go(func() {
		defer func() { modePanic = recover() }()
		mode = s.effectiveMode(ctx, req.Subject)
	})
	latest, latestErr := s.fetchLatest(ctx, req.Subject)
	wg.Wait()
	if levelPanic != nil {
		panic(levelPanic)
	}
	if modePanic != nil {
		panic(modePanic)
	}

	check := &EvolutionCheck{
		Subject:     req.Subject,
		Candidate:   req.Schema,
		Level:       level,
		LevelSource: levelSource,
		Mode:        mode,
	}

	switch {
	case latestErr == nil:
		base := latest.schema()
		check.Base = &base
		check.Type = base.Type
	case noVersions(latestErr):
		check.NewSubject = true
		check.SoftDeleted = IsKind(latestErr, ErrVersionNotFound)
		check.Type = typeOrAvro(req.Type)
	default:
		return nil, latestErr
	}
	check.BaseMoved = req.Previewed && baseMoved(check.Base, req)

	if err := validateSyntax(req.Schema, check.Type); err != nil {
		return nil, err
	}
	if check.NewSubject {
		return check, nil
	}

	compatible, messages, err := s.isCompatible(ctx, req.Subject, req.Schema, check.Type, latest.References)
	switch {
	case err == nil && !compatible && invalidSchemaMessage(messages) != "":
		// the registry answers a schema it cannot parse like an incompatible one
		return nil, &RegistryError{Kind: ErrInvalidSchema, Status: http.StatusOK, Message: invalidSchemaMessage(messages)}
	case err == nil:
		check.CompatibilityKnown = true
		check.Compatible = compatible
		check.Messages = messages
	case unsupported(err):
		check.CompatibilityUnsupported = true
	default:
		return nil, err
	}
	return check, nil
}

// invalidSchemaMessage is the reason the registry gives for a schema it cannot parse, empty for the messages
// of an incompatibility. The registry repeats the whole schema in it, only its details are kept.
func invalidSchemaMessage(messages []string) string {
	for _, message := range messages {
		if !strings.HasPrefix(message, "Invalid schema") {
			continue
		}
		if i := strings.LastIndex(message, "details: "); i >= 0 {
			return message[i+len("details: "):]
		}
		return message
	}
	return ""
}

// noVersions is the answer for a subject that does not exist, or has only soft deleted versions.
func noVersions(err error) bool {
	return IsKind(err, ErrSubjectNotFound) || IsKind(err, ErrVersionNotFound)
}

// baseMoved reports whether base, nil for a subject without versions, is not the base the request was previewed against.
func baseMoved(base *Schema, req EvolutionRequest) bool {
	if base == nil {
		return req.BaseVersion != 0
	}
	return base.Version != req.BaseVersion || base.Id != req.BaseID
}

// evolve registers the candidate, after it made sure the latest version is the base the user previewed.
// The registry has no way to register conditionally, so this narrows the window in which another version
// can sneak in, it does not close it. The registry enforces the compatibility of what it is given.
func (s *DefaultSrClient) evolve(ctx context.Context, req EvolutionRequest) tea.Msg {
	if err := validateText(req.Schema); err != nil {
		return SchemaEvolutionErrMsg{Err: err}
	}

	latest, err := s.fetchLatest(ctx, req.Subject)
	if err != nil && !noVersions(err) {
		return SchemaEvolutionErrMsg{Err: err}
	}
	var base *Schema
	schemaType := typeOrAvro(req.Type)
	var references []srclient.Reference
	if err == nil {
		b := latest.schema()
		base, schemaType, references = &b, b.Type, latest.References
	}

	if req.Previewed && baseMoved(base, req) {
		check, err := s.check(ctx, req)
		if err != nil {
			return SchemaEvolutionErrMsg{Err: err}
		}
		check.BaseMoved = true
		return SchemaEvolutionBaseMovedMsg{Check: *check}
	}
	if err := validateSyntax(req.Schema, schemaType); err != nil {
		return SchemaEvolutionErrMsg{Err: err}
	}

	id, err := s.register(ctx, req.Subject, req.Schema, schemaType, references)
	if err != nil {
		if IsKind(err, ErrTimeout) {
			return s.afterTimeout(ctx, req, latest.Version, err)
		}
		return SchemaEvolutionErrMsg{Err: err}
	}

	version := 0
	if latest, err := s.fetchLatest(ctx, req.Subject); err == nil && latest.Id == id {
		version = latest.Version
	}
	return SchemaEvolvedMsg{Subject: req.Subject, Id: id, Version: version}
}

// afterTimeout finds out whether a registration that timed out got stored anyway.
func (s *DefaultSrClient) afterTimeout(ctx context.Context, req EvolutionRequest, baseVersion int, timeout error) tea.Msg {
	latest, err := s.fetchLatest(ctx, req.Subject)
	switch {
	case err != nil:
		return SchemaEvolutionErrMsg{Err: timeout, MaybeRegistered: true}
	case latest.Schema == req.Schema && latest.Version > baseVersion:
		return SchemaEvolvedMsg{Subject: req.Subject, Id: latest.Id, Version: latest.Version, Recovered: true}
	}
	return SchemaEvolutionErrMsg{Err: timeout}
}

func (s *DefaultSrClient) fetchLatest(ctx context.Context, subject string) (latestVersion, error) {
	var latest latestVersion
	err := s.call(ctx, http.MethodGet, "/subjects/"+url.PathEscape(subject)+"/versions/latest", nil, nil, &latest)
	return latest, err
}

// effectiveLevel is the compatibility level of the subject, or the global one when the subject has none.
// It is empty when neither can be read: the verdict of the registry does not depend on it.
func (s *DefaultSrClient) effectiveLevel(ctx context.Context, subject string) (level, source string) {
	var config struct {
		CompatibilityLevel string `json:"compatibilityLevel"`
	}
	if err := s.call(ctx, http.MethodGet, "/config/"+url.PathEscape(subject), nil, nil, &config); err == nil {
		return config.CompatibilityLevel, LevelFromSubject
	}
	config.CompatibilityLevel = ""
	if err := s.call(ctx, http.MethodGet, "/config", nil, nil, &config); err == nil {
		return config.CompatibilityLevel, LevelFromGlobal
	}
	return "", ""
}

// effectiveMode is the mode of the subject, or the global one when the subject has none.
func (s *DefaultSrClient) effectiveMode(ctx context.Context, subject string) string {
	var mode struct {
		Mode string `json:"mode"`
	}
	query := url.Values{"defaultToGlobal": {"true"}}
	if err := s.call(ctx, http.MethodGet, "/mode/"+url.PathEscape(subject), query, nil, &mode); err == nil {
		return mode.Mode
	}
	mode.Mode = ""
	if err := s.call(ctx, http.MethodGet, "/mode", nil, nil, &mode); err == nil {
		return mode.Mode
	}
	return ""
}

type schemaRequest struct {
	Schema     string               `json:"schema"`
	SchemaType string               `json:"schemaType"`
	References []srclient.Reference `json:"references,omitempty"`
}

// isCompatible asks whether the candidate is compatible with the latest version, according to the subject's level.
// The reasons are asked for with verbose, registries that do not know it answer without them.
func (s *DefaultSrClient) isCompatible(
	ctx context.Context,
	subject, schema, schemaType string,
	references []srclient.Reference,
) (bool, []string, error) {
	var response struct {
		IsCompatible bool     `json:"is_compatible"`
		Messages     []string `json:"messages"`
	}
	path := "/compatibility/subjects/" + url.PathEscape(subject) + "/versions/latest"
	body := schemaRequest{Schema: schema, SchemaType: schemaType, References: references}

	err := s.call(ctx, http.MethodPost, path, url.Values{"verbose": {"true"}}, body, &response)
	var re *RegistryError
	if errors.As(err, &re) && re.Kind == ErrOther && (re.Status == http.StatusBadRequest || re.Status == http.StatusUnprocessableEntity) {
		err = s.call(ctx, http.MethodPost, path, nil, body, &response)
	}
	if err != nil {
		return false, nil, err
	}
	return response.IsCompatible, response.Messages, nil
}

// unsupported is a registry that has no compatibility endpoint, in contrast with a subject it does not know.
func unsupported(err error) bool {
	var re *RegistryError
	if !errors.As(err, &re) || re.Kind != ErrOther {
		return false
	}
	switch re.Status {
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return true
	}
	return false
}

// register stores the schema as given, without normalizing it, and returns its id.
func (s *DefaultSrClient) register(
	ctx context.Context,
	subject, schema, schemaType string,
	references []srclient.Reference,
) (int, error) {
	var response struct {
		Id int `json:"id"`
	}
	body := schemaRequest{Schema: schema, SchemaType: schemaType, References: references}
	err := s.call(ctx, http.MethodPost, "/subjects/"+url.PathEscape(subject)+"/versions", nil, body, &response)
	return response.Id, err
}

func (s *DefaultSrClient) timeout() time.Duration {
	if s.timeoutOverride > 0 {
		return s.timeoutOverride
	}
	return requestTimeout
}

// call sends a request to the registry and decodes its response into out. The request is bound by the timeout,
// a failure is a RegistryError.
func (s *DefaultSrClient) call(ctx context.Context, method, path string, query url.Values, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, s.timeout())
	defer cancel()

	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	address := s.url + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, address, payload)
	if err != nil {
		return classifyError(s.url, err)
	}
	req.Header.Set("Content-Type", registryContentType)
	req.Header.Set("Accept", registryContentType)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return classifyError(s.url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return errorFromResponse(resp)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseSize)).Decode(out); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return classifyError(s.url, ctxErr)
		}
		return &RegistryError{Kind: ErrOther, Status: resp.StatusCode, Message: "unexpected response", Cause: err}
	}
	return nil
}

func typeOrAvro(schemaType string) string {
	if schemaType == "" {
		return SchemaTypeAvro
	}
	return schemaType
}

// validateText finds what no registry accepts, without asking one.
func validateText(schema string) error {
	switch {
	case strings.TrimSpace(schema) == "":
		return &RegistryError{Kind: ErrInvalidSchema, Message: "the schema is empty"}
	case !utf8.ValidString(schema):
		return &RegistryError{Kind: ErrInvalidSchema, Message: "the schema is not valid UTF-8"}
	case len(schema) > MaxSchemaSize:
		return &RegistryError{Kind: ErrInvalidSchema, Message: fmt.Sprintf("the schema is larger than %d bytes", MaxSchemaSize)}
	}
	return nil
}

// validateSyntax checks that an Avro or JSON schema is JSON. There is no parser for protobuf here, the registry answers for it.
func validateSyntax(schema, schemaType string) error {
	if schemaType == SchemaTypeProtobuf {
		return nil
	}
	var syntaxErr *json.SyntaxError
	if err := json.Unmarshal([]byte(strings.TrimPrefix(schema, "\uFEFF")), new(any)); err != nil {
		message := err.Error()
		if errors.As(err, &syntaxErr) {
			message = fmt.Sprintf("not valid JSON at offset %d: %s", syntaxErr.Offset, syntaxErr.Error())
		}
		return &RegistryError{Kind: ErrInvalidSchema, Message: message}
	}
	return nil
}

// ValidateSchemaText is what is checked of a schema before the registry is asked. Its syntax is only checked
// for the type of an Avro or JSON schema, not when the type is not known yet.
func ValidateSchemaText(schema, schemaType string) error {
	if err := validateText(schema); err != nil {
		return err
	}
	if schemaType == "" {
		return nil
	}
	return validateSyntax(schema, schemaType)
}
