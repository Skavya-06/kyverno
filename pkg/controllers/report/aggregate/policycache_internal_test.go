package aggregate

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/kyverno/kyverno/api/kyverno"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/sets"
)

func TestPrunePolicyCache(t *testing.T) {
	t.Parallel()
	c := &controller{
		polrLister:      newReportLister(t, "policyreports", "default", "polr-1", "polr-uid"),
		cpolrLister:     newReportLister(t, "clusterpolicyreports", "", "cpolr-1", "cpolr-uid"),
		managedSelector: labels.SelectorFromSet(labels.Set{kyverno.LabelAppManagedBy: kyverno.ValueKyvernoApp}),
		cacheMu:         &sync.Mutex{},
		reportUUIDToPolicyCache: map[string]sets.Set[string]{
			"polr-uid":      sets.New("pol-a"),
			"cpolr-uid":     sets.New("pol-b"),
			"deleted-uid":   sets.New("pol-c"),
			"other-deleted": sets.New("pol-d"),
		},
	}

	c.prunePolicyCache()

	assert.Equal(t, map[string]sets.Set[string]{
		"polr-uid":  sets.New("pol-a"),
		"cpolr-uid": sets.New("pol-b"),
	}, c.reportUUIDToPolicyCache)
}

func TestPrunePolicyCacheListErrorPreservesCache(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		polrLister  bool
		cpolrLister bool
	}{
		{name: "namespaced lister failure", polrLister: true},
		{name: "cluster lister failure", cpolrLister: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var polrLister = newReportLister(t, "policyreports", "default", "polr-1", "polr-uid")
			if tt.polrLister {
				polrLister = failingLister{}
			}
			var cpolrLister = newReportLister(t, "clusterpolicyreports", "", "cpolr-1", "cpolr-uid")
			if tt.cpolrLister {
				cpolrLister = failingLister{}
			}
			c := &controller{
				polrLister:      polrLister,
				cpolrLister:     cpolrLister,
				managedSelector: labels.SelectorFromSet(labels.Set{kyverno.LabelAppManagedBy: kyverno.ValueKyvernoApp}),
				cacheMu:         &sync.Mutex{},
				reportUUIDToPolicyCache: map[string]sets.Set[string]{
					"polr-uid":    sets.New("pol-a"),
					"deleted-uid": sets.New("pol-b"),
				},
			}

			c.prunePolicyCache()

			assert.Equal(t, map[string]sets.Set[string]{
				"polr-uid":    sets.New("pol-a"),
				"deleted-uid": sets.New("pol-b"),
			}, c.reportUUIDToPolicyCache)
		})
	}
}

func TestRunPolicyCacheCleanupStopsOnContextCancel(t *testing.T) {
	t.Parallel()
	c := &controller{
		polrLister:      newReportLister(t, "policyreports", "default", "polr-1", "polr-uid"),
		cpolrLister:     newReportLister(t, "clusterpolicyreports", "", "cpolr-1", "cpolr-uid"),
		managedSelector: labels.SelectorFromSet(labels.Set{kyverno.LabelAppManagedBy: kyverno.ValueKyvernoApp}),
		cacheMu:         &sync.Mutex{},
		reportUUIDToPolicyCache: map[string]sets.Set[string]{
			"polr-uid":    sets.New("pol-a"),
			"deleted-uid": sets.New("pol-b"),
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	ticks := make(chan time.Time, 1)
	done := make(chan struct{})
	go func() {
		c.runPolicyCacheCleanup(ctx, ticks)
		close(done)
	}()

	ticks <- time.Now()
	require.Eventually(t, func() bool {
		c.cacheMu.Lock()
		defer c.cacheMu.Unlock()
		_, exists := c.reportUUIDToPolicyCache["deleted-uid"]
		return !exists
	}, time.Second, time.Millisecond)

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cleanup loop did not stop after context cancellation")
	}
	assert.Equal(t, map[string]sets.Set[string]{"polr-uid": sets.New("pol-a")}, c.reportUUIDToPolicyCache)
}
