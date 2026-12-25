package daemon

import (
	"errors"
	"fmt"

	"github.com/mutagen-io/mutagen/pkg/identifier"
	"github.com/mutagen-io/mutagen/pkg/synchronization"
	"github.com/mutagen-io/mutagen/pkg/url"

	"github.com/frnhr/mutascope/internal/session"
)

// validate checks the parts of a session state that convert reads.
//
// Mutagen's own State.EnsureValid is not used. It also validates the session
// configuration, and without Mutagen's SSPL-licensed code it rejects every
// session that uses an SSPL-only feature such as Zstandard compression.
func validate(state *synchronization.State) error {
	switch {
	case state == nil:
		return errors.New("nil state")
	case state.Session == nil:
		return errors.New("nil session")
	case !identifier.IsValid(state.Session.Identifier):
		return errors.New("invalid session identifier")
	case state.AlphaState == nil:
		return errors.New("nil alpha state")
	case state.BetaState == nil:
		return errors.New("nil beta state")
	}
	// URL validation also makes URL.Format safe: it panics on a URL of an
	// unknown protocol.
	if err := validateURL(state.Session.Alpha); err != nil {
		return fmt.Errorf("invalid alpha URL: %w", err)
	}
	if err := validateURL(state.Session.Beta); err != nil {
		return fmt.Errorf("invalid beta URL: %w", err)
	}
	return nil
}

func validateURL(endpoint *url.URL) error {
	if err := endpoint.EnsureValid(); err != nil {
		return err
	}
	if endpoint.Kind != url.Kind_Synchronization {
		return errors.New("not a synchronization URL")
	}
	return nil
}

// convert turns a Mutagen session state into Mutascope's model. The state must
// have passed validate.
func convert(state *synchronization.State) session.Session {
	// MarshalText cannot fail: it maps unknown statuses to "unknown".
	statusText, _ := state.Status.MarshalText()

	result := session.Session{
		Identifier:       state.Session.Identifier,
		Name:             state.Session.Name,
		Labels:           state.Session.Labels,
		Alpha:            convertEndpoint(state.AlphaState),
		Beta:             convertEndpoint(state.BetaState),
		Paused:           state.Session.Paused,
		Status:           session.Status(statusText),
		LastError:        state.LastError,
		SuccessfulCycles: state.SuccessfulCycles,
		Conflicts:        uint64(len(state.Conflicts)) + state.ExcludedConflicts,
	}
	// An empty prefix leaves Docker environment variables out of the URL.
	result.Alpha.URL = state.Session.Alpha.Format("")
	result.Beta.URL = state.Session.Beta.Format("")
	return result
}

func convertEndpoint(state *synchronization.EndpointState) session.Endpoint {
	endpoint := session.Endpoint{
		Connected:          state.Connected,
		Scanned:            state.Scanned,
		Directories:        state.Directories,
		Files:              state.Files,
		SymbolicLinks:      state.SymbolicLinks,
		TotalFileSize:      state.TotalFileSize,
		ScanProblems:       uint64(len(state.ScanProblems)) + state.ExcludedScanProblems,
		TransitionProblems: uint64(len(state.TransitionProblems)) + state.ExcludedTransitionProblems,
	}
	if progress := state.StagingProgress; progress != nil {
		endpoint.Staging = &session.Staging{
			Path:          progress.Path,
			ReceivedFiles: progress.ReceivedFiles,
			ExpectedFiles: progress.ExpectedFiles,
			ReceivedSize:  progress.TotalReceivedSize,
		}
	}
	return endpoint
}
