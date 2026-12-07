// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package releaseworkflow

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/autobrr/upbrr/pkg/api"
)

// The web UI prepares a source before trackers are chosen and then asks for
// projections directly. Trackers that need per-file inspection (SAM) must still
// get a preparation that collects it, or their rules block for missing evidence.
func TestProjectionRefreshesPreparationForSelectedProgrammeDemand(t *testing.T) {
	t.Parallel()
	preparer := testPreparer()
	basePrepare := preparer.PrepareFunc
	var collected atomic.Bool
	preparer.PrepareFunc = func(ctx context.Context, input api.PrepareInput) (api.PrepareResult, error) {
		if !input.RequirePrepared && input.MetadataRequirements.InspectProgrammeTracks {
			collected.Store(true)
		}
		return basePrepare(ctx, input)
	}
	module, _ := newTestModule(t, preparer, WithClock(&selectionEnrichmentClock{}), WithInputReadinessEvaluator(selectionDemandEvaluator{programmeOnly: true}))
	current := executeCommand(t, module, CreateWorkflowCommand{Instructions: api.ReleaseFactInstructions{}})
	current = executeCommand(t, module, PrepareReleaseCommand{
		WorkflowID:       current.Workflow.ID,
		ExpectedRevision: current.Workflow.Revision,
		Input:            api.PrepareInput{SourcePath: t.TempDir()},
	})
	if collected.Load() {
		t.Fatal("preparation without selected trackers collected programme tracks")
	}

	updated, err := module.Continue(t.Context(), testOwnerID, api.ContinueReleaseWorkflowRequest{
		Authority: &api.WorkflowAuthority{
			WorkflowID:       current.Workflow.ID,
			ExpectedRevision: current.Workflow.Revision,
		},
		IdempotencyKey: "projection-demand",
		Goal:           api.WorkflowGoalTrackersProjected,
		Intent:         api.WorkflowIntent{TrackerIDs: []api.TrackerID{"BETA"}},
	})
	if err != nil {
		t.Fatalf("continue tracker projection: %v", err)
	}
	if updated.Operation == nil || updated.PreparationOperationID == "" {
		t.Fatal("projection did not start the preparation its selected trackers need")
	}
	waitForWorkflowOperation(t, module, updated.Workflow.ID, updated.Operation.ID, func(status api.WorkflowOperationStatus) bool {
		return isTerminalProgressStatus(status.Status)
	})
	if !collected.Load() {
		t.Fatal("selected programme demand was not collected before projection")
	}
}
