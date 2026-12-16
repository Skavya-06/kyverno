package ttl

import (
	"context"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/kyverno/kyverno/pkg/auth/checker"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

type mockMetaObj struct {
	metav1.ObjectMeta
}

func TestParseDeletionTime(t *testing.T) {
	// Test cases
	tests := []struct {
		creationTime         time.Time
		ttlValue             string
		expectedDeletionTime time.Time
		expectError          bool
	}{
		// Test case 1: ttlValue is a valid duration
		{
			creationTime:         time.Date(2023, 7, 18, 12, 0, 0, 0, time.UTC),
			ttlValue:             "2h30m",
			expectedDeletionTime: time.Date(2023, 7, 18, 14, 30, 0, 0, time.UTC),
			expectError:          false,
		},
		// Test case 2: ttlValue is in RFC3339 format
		{
			creationTime:         time.Date(2023, 7, 18, 12, 0, 0, 0, time.UTC),
			ttlValue:             "2023-07-19T120000Z",
			expectedDeletionTime: time.Date(2023, 7, 19, 12, 0, 0, 0, time.UTC),
			expectError:          false,
		},
		// Test case 3: ttlValue is in custom date format
		{
			creationTime:         time.Date(2023, 7, 18, 12, 0, 0, 0, time.UTC),
			ttlValue:             "2023-07-19",
			expectedDeletionTime: time.Date(2023, 7, 19, 0, 0, 0, 0, time.UTC),
			expectError:          false,
		},
		// Test case 4: Invalid ttlValue
		{
			creationTime: time.Date(2023, 7, 18, 12, 0, 0, 0, time.UTC),
			ttlValue:     "invalid-value",
			expectError:  true,
		},
	}

	for _, test := range tests {
		var deletionTime time.Time
		metaObj := &mockMetaObj{
			ObjectMeta: metav1.ObjectMeta{
				CreationTimestamp: metav1.NewTime(test.creationTime),
			},
		}
		err := parseDeletionTime(metaObj, &deletionTime, test.ttlValue)
		if test.expectError {
			if err == nil {
				t.Errorf("Expected an error but got nil for ttlValue: %s", test.ttlValue)
			}
		} else {
			if err != nil {
				t.Errorf("Expected no error but got: %v for ttlValue: %s", err, test.ttlValue)
			}
			if !deletionTime.Equal(test.expectedDeletionTime) {
				t.Errorf("Expected deletion time: %v but got: %v for ttlValue: %s",
					test.expectedDeletionTime, deletionTime, test.ttlValue)
			}
		}
	}
}

type contextKey struct{}

type recordingAuthChecker struct {
	ctxs    []context.Context
	allowed bool
	err     error
}

func (c *recordingAuthChecker) Check(ctx context.Context, _, _, _, _, _, _, _ string) (*checker.AuthResult, error) {
	c.ctxs = append(c.ctxs, ctx)
	if c.err != nil {
		return nil, c.err
	}
	return &checker.AuthResult{Allowed: c.allowed}, nil
}

func TestHasResourcePermissionsPropagatesContext(t *testing.T) {
	t.Parallel()
	ctx := context.WithValue(context.Background(), contextKey{}, "request")
	authChecker := &recordingAuthChecker{allowed: true}
	if !HasResourcePermissions(ctx, logr.Discard(), schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}, authChecker) {
		t.Fatal("expected permission check to pass")
	}
	if len(authChecker.ctxs) != 3 {
		t.Fatalf("expected 3 permission checks, got %d", len(authChecker.ctxs))
	}
	for i, got := range authChecker.ctxs {
		if got != ctx {
			t.Fatalf("check %d did not receive caller context", i)
		}
	}
}

func TestHasResourcePermissionsRespectsCanceledContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	authChecker := &recordingAuthChecker{err: ctx.Err()}
	if HasResourcePermissions(ctx, logr.Discard(), schema.GroupVersionResource{Resource: "deployments"}, authChecker) {
		t.Fatal("expected canceled permission check to fail")
	}
	if len(authChecker.ctxs) != 1 || authChecker.ctxs[0].Err() == nil {
		t.Fatal("expected checker to receive canceled context")
	}
}
