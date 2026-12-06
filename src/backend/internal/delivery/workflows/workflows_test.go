package workflows

import (
	"context"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

// A step keeps window activities running and starts the next one as soon as one ends, not when a whole batch has.
func TestAStepKeepsItsWindowBusy(t *testing.T) {
	var mu sync.Mutex
	running, most, order := 0, 0, []int64{}
	work := func(_ context.Context, id int64) error {
		mu.Lock()
		running++
		most = max(most, running)
		mu.Unlock()
		time.Sleep(time.Duration(id) * 5 * time.Millisecond) // the first one is the slowest
		mu.Lock()
		running--
		order = append(order, id)
		mu.Unlock()
		return nil
	}
	steps := func(ctx workflow.Context, ids []int64) (int, error) {
		done := 0
		ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: time.Minute})
		err := forAll(ctx, ids, 3, &done, func(id int64) workflow.Future { return workflow.ExecuteActivity(ctx, "Work", id) })
		return done, err
	}

	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivityWithOptions(work, activity.RegisterOptions{Name: "Work"})
	env.RegisterWorkflow(steps)
	env.ExecuteWorkflow(steps, []int64{40, 1, 1, 1, 1, 1, 1})

	var done int
	if err := env.GetWorkflowResult(&done); err != nil || done != 7 {
		t.Fatalf("every item done: %d %v", done, err)
	}

	if most != 3 || order[len(order)-1] != 40 {
		t.Fatalf("at most 3 at once, the short ones pass the slow one: %d %v", most, order)
	}
}
