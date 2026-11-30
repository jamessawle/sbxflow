// Package configuration defines declaration linking, semantic rules, and
// derived trust policy.
package configuration

import (
	"path"

	"github.com/jamessawle/sbxflow/internal/ports/declaration"
)

type SourceType = declaration.SourceType

const (
	SourceGit   = declaration.SourceGit
	SourceOCI   = declaration.SourceOCI
	SourceLocal = declaration.SourceLocal
)

type Configuration = declaration.Configuration
type LifecycleTarget = declaration.LifecycleTarget
type LocalKit = declaration.LocalKit
type LocalKitRequest = declaration.LocalKitRequest

// AgentKitIndex identifies the local agent kit among local kit requests.
const AgentKitIndex = declaration.AgentKitIndex

type Sandbox = declaration.Sandbox
type Workspace = declaration.Workspace
type WorkspaceMode = declaration.WorkspaceMode

const (
	WorkspaceModeDirect = declaration.WorkspaceModeDirect
	WorkspaceModeClone  = declaration.WorkspaceModeClone
)

type Network = declaration.Network
type Hooks = declaration.Hooks
type Command = declaration.Command
type Kits = declaration.Kits
type Source = declaration.Source
type Selection = declaration.Selection
type TargetResolver = declaration.TargetResolver

// LocalKitRequests returns the filesystem inputs needed for linked local
// selections in declaration order.
func LocalKitRequests(linked LinkedConfiguration) []LocalKitRequest {
	requests := make([]LocalKitRequest, 0)
	for _, selection := range linked.Selections {
		if selection.Source.Type != SourceLocal {
			continue
		}
		requests = append(requests, LocalKitRequest{
			Index:  selection.Index,
			Source: selection.Selection.Source,
			Root:   selection.Source.Root,
			Kit:    selection.Selection.Kit,
		})
	}
	if linked.AgentKitLocal {
		requests = append(requests, LocalKitRequest{
			Index:  AgentKitIndex,
			Source: "sandbox.agent",
			Root:   path.Dir(linked.AgentKit),
			Kit:    path.Base(linked.AgentKit),
		})
	}
	return requests
}
