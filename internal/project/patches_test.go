package project

import (
	"testing"
	"time"
)

func TestUpgradeTodosAreTheSameInClonesThatUpgradeOnTheSameDay(t *testing.T) {
	morning := time.Date(2026, 12, 13, 8, 15, 0, 0, time.FixedZone("", 2*3600))
	evening := time.Date(2026, 12, 13, 19, 40, 0, 0, time.UTC)
	if structureTodo(morning) != structureTodo(evening) || runnablesTodo([]string{"routes"}, nil, morning) != runnablesTodo([]string{"routes"}, nil, evening) {
		t.Fatal("two clones that upgrade on the same day write different todo files, which conflict when they meet")
	}
}
