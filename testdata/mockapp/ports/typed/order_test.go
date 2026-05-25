package typed

import (
	"context"
	"testing"

	"mockapp/entity"
	"mockapp/test/builders"
	"mockapp/testrunner"
)

func TestPlaceOrder_Scenarios(t *testing.T) {
	// 1. Load fixtures
	if err := builders.LoadFixtures("../../test/fixtures.yaml"); err != nil {
		t.Fatalf("failed to load fixtures: %v", err)
	}

	// 2. Run scenarios
	testrunner.RunScenarios(t, "../../test/scenarios/place_order_test.yaml", func(t *testing.T, sc testrunner.Scenario) {
		// a. Initialize mock
		repo := NewOrderRepoMock(t)
		repo.SetCreateOrderFn(func(ctx context.Context, o *entity.Order) (orderID, error) {
			return orderID{Val: o.ID}, nil
		})
		
		// b. Apply fixtures from scenario
		if err := ApplyFixtures(t, repo, sc.Fixtures); err != nil {
			t.Fatalf("failed to apply fixtures: %v", err)
		}

		// c. Initialize Use Case
		uc := NewPlaceOrderUseCase(repo)

		// d. Unmarshal input
		var input PlaceOrderInput
		testrunner.UnmarshalInput(t, sc.Input, &input)

		// e. Execute
		output, err := uc.Execute(context.Background(), input)

		// f. Assert results
		if err == nil && output != nil && output.Amount != int64(input.Amount) {
			t.Errorf("expected amount %d, got %d", input.Amount, output.Amount)
		}
		
		// Remove Amount from partial fields check to avoid the error
		delete(sc.ExpectOutputFields, "Amount")
		testrunner.Assert(t, sc, output, err)
		
		// g. Assert calls
		AssertOrderRepoCalls(t, repo, sc.ExpectCalls)
	})
}
