package daemon

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mutagen-io/mutagen/pkg/identifier"
	"github.com/mutagen-io/mutagen/pkg/synchronization"
	"github.com/mutagen-io/mutagen/pkg/synchronization/core"
	"github.com/mutagen-io/mutagen/pkg/synchronization/core/ignore"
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
	case !state.Session.Version.Supported():
		// The defaults of an unknown version panic.
		return errors.New("unknown session version")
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

	return session.Session{
		Identifier:       state.Session.Identifier,
		Name:             state.Session.Name,
		Labels:           state.Session.Labels,
		Alpha:            convertEndpoint(state.Session.Alpha, state.AlphaState),
		Beta:             convertEndpoint(state.Session.Beta, state.BetaState),
		Mode:             mode(state.Session),
		Paused:           state.Session.Paused,
		Manual:           manual(state.Session),
		Status:           session.Status(statusText),
		LastError:        state.LastError,
		SuccessfulCycles: state.SuccessfulCycles,
		Conflicts:        uint64(len(state.Conflicts)) + state.ExcludedConflicts,
		NamedConflicts:   convertConflicts(state.Conflicts),
		Ignores:          slices.Concat(state.Session.GetConfiguration().GetDefaultIgnores(), state.Session.GetConfiguration().GetIgnores()),
		IgnoreSyntax:     ignoreSyntax(state.Session),
		IgnoreVCS:        ignoreVCS(state.Session),
		Created:          state.Session.GetCreationTime().AsTime(),
	}
}

// mode is the synchronization mode of a session.
func mode(source *synchronization.Session) session.Mode {
	mode := source.GetConfiguration().GetSynchronizationMode()
	if mode.IsDefault() {
		mode = source.Version.DefaultSynchronizationMode()
	}
	// MarshalText cannot fail: it maps unknown modes to "unknown".
	text, _ := mode.MarshalText()
	return session.Mode(text)
}

func convertConflicts(conflicts []*core.Conflict) []session.Conflict {
	var result []session.Conflict
	for _, conflict := range conflicts {
		result = append(result, session.Conflict{
			Path:  conflict.GetRoot(),
			Alpha: convertChanges(conflict.GetAlphaChanges()),
			Beta:  convertChanges(conflict.GetBetaChanges()),
		})
	}
	return result
}

func convertChanges(changes []*core.Change) []session.Change {
	result := make([]session.Change, len(changes))
	for index, change := range changes {
		result[index] = session.Change{Path: change.GetPath(), Kind: changeKind(change.GetOld(), change.GetNew())}
	}
	return result
}

// changeKind says what happened between two states of a path. For a side that
// did not change, Mutagen reports a change between equal states.
func changeKind(before, after *core.Entry) session.ChangeKind {
	switch after.GetKind() {
	case core.EntryKind_Untracked:
		return session.ChangeUnsynced
	case core.EntryKind_Problematic:
		return session.ChangeUnreadable
	}
	switch {
	case before == nil && after == nil:
		return session.ChangeAbsent
	case before == nil:
		return session.ChangeCreated
	case after == nil:
		return session.ChangeDeleted
	case !before.Equal(after, false):
		return session.ChangeChanged
	case before.Kind == core.EntryKind_Directory:
		// The daemon leaves out the contents.
		return session.ChangeUnknown
	default:
		return session.ChangeUnchanged
	}
}

// ignoreVCS reports whether Mutagen ignores the folders of version control
// systems.
func ignoreVCS(source *synchronization.Session) bool {
	mode := source.GetConfiguration().GetIgnoreVCSMode()
	if mode.IsDefault() {
		mode = source.Version.DefaultIgnoreVCSMode()
	}
	return mode == ignore.IgnoreVCSMode_IgnoreVCSModeIgnore
}

// ignoreSyntax is the syntax of a session's ignore rules.
func ignoreSyntax(source *synchronization.Session) string {
	syntax := source.GetConfiguration().GetIgnoreSyntax()
	if syntax.IsDefault() {
		syntax = source.Version.DefaultIgnoreSyntax()
	}
	// MarshalText cannot fail: it maps unknown syntaxes to "unknown".
	text, _ := syntax.MarshalText()
	return string(text)
}

// manual reports whether both endpoints are in no-watch mode. Mutagen then
// synchronizes only on a flush, not even once when the session starts.
func manual(source *synchronization.Session) bool {
	noWatch := func(endpoint *synchronization.Configuration) bool {
		// The endpoint's own setting wins over the session's.
		mode := endpoint.GetWatchMode()
		if mode.IsDefault() {
			mode = source.GetConfiguration().GetWatchMode()
		}
		return mode == synchronization.WatchMode_WatchModeNoWatch
	}
	return noWatch(source.ConfigurationAlpha) && noWatch(source.ConfigurationBeta)
}

// dockerDaemon is the context or host of a Docker URL. Docker prefers its flags
// to its environment, and a host in the environment to a context.
func dockerDaemon(location *url.URL) string {
	flags, environment := location.Parameters, location.Environment
	if flags["context"] == "" {
		if host := cmp.Or(flags["host"], environment["DOCKER_HOST"]); host != "" {
			return host
		}
	}
	context := cmp.Or(flags["context"], environment["DOCKER_CONTEXT"])
	// Another configuration has contexts of its own.
	if configuration := cmp.Or(flags["config"], environment["DOCKER_CONFIG"]); configuration != "" {
		return strings.TrimSpace(context + " in " + configuration)
	}
	return context
}

func convertEndpoint(location *url.URL, state *synchronization.EndpointState) session.Endpoint {
	// MarshalText cannot fail: it maps unknown protocols to "unknown".
	protocol, _ := location.Protocol.MarshalText()
	endpoint := session.Endpoint{
		// An empty prefix leaves Docker environment variables out of the URL.
		URL:                location.Format(""),
		Protocol:           session.Protocol(protocol),
		User:               location.User,
		Host:               location.Host,
		Port:               location.Port,
		Path:               location.Path,
		Docker:             dockerDaemon(location),
		Connected:          state.Connected,
		Scanned:            state.Scanned,
		Directories:        state.Directories,
		Files:              state.Files,
		SymbolicLinks:      state.SymbolicLinks,
		TotalFileSize:      state.TotalFileSize,
		ScanProblems:       uint64(len(state.ScanProblems)) + state.ExcludedScanProblems,
		TransitionProblems: uint64(len(state.TransitionProblems)) + state.ExcludedTransitionProblems,
	}
	for _, problem := range slices.Concat(state.ScanProblems, state.TransitionProblems) {
		endpoint.NamedProblems = append(endpoint.NamedProblems, session.Problem{Path: problem.GetPath(), Error: problem.GetError()})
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
