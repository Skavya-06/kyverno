package webhook

import (
	"context"
	"testing"

	policiesv1beta1 "github.com/kyverno/api/api/policies.kyverno.io/v1beta1"
	"github.com/kyverno/kyverno/pkg/config"
	engineapi "github.com/kyverno/kyverno/pkg/engine/api"
	"github.com/kyverno/kyverno/pkg/toggle"
	"github.com/stretchr/testify/require"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

type failurePolicyToggleToggles struct {
	toggle.Toggles
	forceFailurePolicyIgnore bool
}

func (t failurePolicyToggleToggles) ForceFailurePolicyIgnore() bool {
	return t.forceFailurePolicyIgnore
}

func TestBuildWebhookRulesUsesFailurePolicyIgnoreToggleFromContext(t *testing.T) {
	t.Parallel()
	match := &admissionregistrationv1.MatchResources{
		ResourceRules: []admissionregistrationv1.NamedRuleWithOperations{{
			RuleWithOperations: admissionregistrationv1.RuleWithOperations{
				Operations: []admissionregistrationv1.OperationType{admissionregistrationv1.Create},
				Rule: admissionregistrationv1.Rule{
					APIGroups:   []string{""},
					APIVersions: []string{"v1"},
					Resources:   []string{"pods"},
				},
			},
		}},
	}
	for _, test := range []struct {
		name           string
		spec           policiesv1beta1.ValidatingPolicySpec
		wantWebhookSub string
	}{
		{
			name: "basic",
			spec: policiesv1beta1.ValidatingPolicySpec{
				MatchConstraints: match,
			},
			wantWebhookSub: "-fail",
		},
		{
			name: "fine-grained",
			spec: policiesv1beta1.ValidatingPolicySpec{
				MatchConstraints: &admissionregistrationv1.MatchResources{
					MatchPolicy:   ptr.To(admissionregistrationv1.Exact),
					ResourceRules: match.ResourceRules,
				},
			},
			wantWebhookSub: "-fail-finegrained",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			policy := engineapi.NewValidatingPolicy(&policiesv1beta1.ValidatingPolicy{
				ObjectMeta: metav1.ObjectMeta{Name: "require-labels"},
				Spec:       test.spec,
			})
			build := func(ctx context.Context) []admissionregistrationv1.ValidatingWebhook {
				return buildWebhookRules(
					ctx,
					config.NewDefaultConfiguration(false),
					"",
					config.ValidatingPolicyWebhookName,
					"/vpol",
					0,
					nil,
					[]engineapi.GenericPolicy{policy},
					NewExpressionCache(),
				)
			}

			webhooks := build(context.Background())
			require.Len(t, webhooks, 1)
			require.NotNil(t, webhooks[0].FailurePolicy)
			require.Equal(t, admissionregistrationv1.Fail, *webhooks[0].FailurePolicy)
			require.Contains(t, webhooks[0].Name, test.wantWebhookSub)

			ctx := toggle.NewContext(context.Background(), failurePolicyToggleToggles{
				Toggles:                  toggle.FromContext(context.Background()),
				forceFailurePolicyIgnore: true,
			})
			webhooks = build(ctx)
			require.Len(t, webhooks, 1)
			require.NotNil(t, webhooks[0].FailurePolicy)
			require.Equal(t, admissionregistrationv1.Ignore, *webhooks[0].FailurePolicy)
			require.Contains(t, webhooks[0].Name, "-ignore")
		})
	}
}
