package sradmin

import (
	"fmt"
	"github.com/jonas-grgt/ktea/async"
	"slices"
	"sync"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
)

type SubjectsListedMsg struct {
	Subjects []Subject
	ReqID    async.ReqID
}

type SubjectListingErrorMsg struct {
	Err   error
	ReqID async.ReqID
}

type SubjectListingStartedMsg struct {
	subjects chan []Subject
	err      chan error
	// ReqID is set by the page that requested the listing, and copied into its result.
	ReqID async.ReqID
}

// NewSubjectListingStartedMsg returns a listing that completes with subjects, or with err when not nil.
func NewSubjectListingStartedMsg(subjects []Subject, err error) SubjectListingStartedMsg {
	msg := SubjectListingStartedMsg{subjects: make(chan []Subject, 1), err: make(chan error, 1)}
	if err != nil {
		msg.err <- err
	} else {
		msg.subjects <- subjects
	}
	return msg
}

// AwaitCompletion return
// a SubjectsListedMsg upon success
// or SubjectListingErrorMsg upon failure.
func (msg *SubjectListingStartedMsg) AwaitCompletion() tea.Msg {
	select {
	case subjects := <-msg.subjects:
		return SubjectsListedMsg{Subjects: subjects, ReqID: msg.ReqID}
	case err := <-msg.err:
		log.Error("Failed to fetch subjects", "err", err)
		return SubjectListingErrorMsg{Err: err, ReqID: msg.ReqID}
	}
}

func (s *DefaultSrClient) ListSubjects() tea.Msg {
	// buffered, the listing must not block when its result is never awaited
	subjectsChan := make(chan []Subject, 1)
	errChan := make(chan error, 1)

	go s.doListSubject(subjectsChan, errChan)

	return SubjectListingStartedMsg{subjects: subjectsChan, err: errChan}
}

type Subject struct {
	Name          string
	Versions      []int
	Compatibility string
	Deleted       bool
}

func (s *Subject) LatestVersion() int {
	return slices.Max(s.Versions)
}

func (s *DefaultSrClient) doListSubject(
	subjectsChan chan []Subject,
	errChan chan error,
) {
	maybeIntroduceLatency()

	var (
		subjectNames []string
		err          error
	)

	subjectNames, err = s.client.GetSubjectsIncludingDeleted()
	if err != nil {
		errChan <- err
		return
	}

	subjects := make([]Subject, len(subjectNames))
	active, _ := s.client.GetSubjects()
	for i, name := range subjectNames {
		deleted := !slices.Contains(active, name)
		subjects[i] = Subject{Name: name, Deleted: deleted}
	}

	versionResults := make([][]int, len(subjects))
	compResults := make([]string, len(subjects))

	var wg sync.WaitGroup
	errs := make(chan error, len(subjects)*2) // buffer for errors

	for i, subj := range subjects {
		// Version can only be fetched if the subject is not deleted
		name := subj.Name
		idx := i
		if !subj.Deleted {
			wg.Go(func() {
				versions, err := s.client.GetSchemaVersions(name)
				if err != nil {
					errs <- fmt.Errorf("get versions %s: %w", name, err)
					return
				}
				versionResults[idx] = versions
			})
		}

		wg.Go(func() {
			comp, err := s.client.GetCompatibilityLevel(name, true)
			if err != nil {
				errs <- fmt.Errorf("get compatibility %s: %w", name, err)
				return
			}
			compResults[idx] = comp.String()
		})
	}

	wg.Wait()
	close(errs)

	// return first error if any
	for e := range errs {
		if e != nil {
			errChan <- e
			return
		}
	}

	for i := range subjects {
		subjects[i].Versions = versionResults[i]
		subjects[i].Compatibility = compResults[i]
	}

	s.mu.Lock()
	s.subjects = subjects
	s.mu.Unlock()

	subjectsChan <- subjects
}
