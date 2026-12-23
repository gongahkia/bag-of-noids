package workrun

import (
	"cmp"
	"errors"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

func classifyRequestRecovery(err error, readOnly bool) *worksession.RequestRecovery {
	if err == nil {
		return nil
	}
	if errors.Is(err, agent.ErrBudget) {
		return &worksession.RequestRecovery{Kind: "work_budget", Summary: "This request exhausted its execution budget.", Repair: "Inspect retained work and remaining limits before reviewing any additional work."}
	}
	if agent.IsTimeout(err) {
		return &worksession.RequestRecovery{Kind: "execution_timeout", RetrySafe: false, Summary: "A deadline expired. Retained work may be partially complete.", Repair: "Inspect completed steps, outputs and action receipts before preparing additional work. A fresh scope and remaining-budget review is required; do not repeat uncertain effects."}
	}
	diagnostic := agent.ProviderDiagnosticFrom(err)
	var empty agent.EmptyModelOutput
	if errors.As(err, &empty) {
		return &worksession.RequestRecovery{Kind: "empty_model_output", RetrySafe: readOnly,
			Summary: "The selected provider returned no visible answer or usable tool call.",
			Repair:  "Inspect the retained output and the model's response limits before reviewing another attempt."}
	}
	if diagnostic != nil && diagnostic.Transport == "cli" {
		return &worksession.RequestRecovery{Kind: "worker_unavailable", RetrySafe: readOnly, Summary: "A configured CLI worker failed; its retained work remains available for inspection.", Repair: "Inspect the worker output and repair its original CLI setup. Preserve completed steps and original scope; any uncertain external action needs reconciliation before a reviewed retry."}
	}
	var status agent.ProviderHTTPError
	result := &worksession.RequestRecovery{RetrySafe: readOnly}
	var classification int
	if errors.As(err, &status) {
		classification, result.Status = status.Status, status.Status
	} else if diagnostic != nil && diagnostic.Phase == "failed" {
		switch cmp.Or(diagnostic.Code, diagnostic.Type) {
		case "invalid_api_key", "authentication_error":
			classification = 401
		case "permission_error", "model_not_found":
			classification = 403
		case "rate_limit_error", "rate_limit_exceeded":
			classification = 429
		}
	}
	if diagnostic != nil && diagnostic.QuotaExhausted() {
		classification = 402
	}
	switch classification {
	case 401:
		result.Kind = "credentials"
		result.Summary = "The selected model provider rejected this request's credentials."
		result.Repair = "Repair credentials for the original provider in Models, then prepare an explicit reviewed retry."
	case 403, 404:
		result.Kind = "model_access"
		result.Summary = "The provider rejected access to the selected model or endpoint."
		result.Repair = "Check model access and endpoint configuration in Models. Keep the original task scope when reviewing a retry."
	case 402:
		result.Kind = "provider_budget"
		result.Summary = "The model provider rejected the request for an account or credit requirement."
		result.Repair = "Inspect the provider account's limits, then return to review the original request."
	case 429:
		result.Kind = "rate_limit"
		result.Summary = "The selected provider is still rate limiting this request after bounded retries."
		result.Repair = "Wait for provider capacity or repair its limits, then explicitly review a retry."
	default:
		return nil
	}
	if !readOnly {
		result.Repair = "Inspect original actions and receipts before retrying; this task already attempted work that may have effects."
	}
	return result
}
