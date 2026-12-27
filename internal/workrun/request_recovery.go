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
		return &worksession.RequestRecovery{Kind: "work_budget", Summary: "This reached its limit before it finished.", Repair: "See what it finished before asking for more."}
	}
	if agent.IsTimeout(err) {
		return &worksession.RequestRecovery{Kind: "execution_timeout", RetrySafe: false, Summary: "This ran out of time, so it may be only partly done.", Repair: "See what it finished before trying again. Don't repeat anything that may already have been sent or changed."}
	}
	diagnostic := agent.ProviderDiagnosticFrom(err)
	var empty agent.EmptyModelOutput
	if errors.As(err, &empty) {
		return &worksession.RequestRecovery{Kind: "empty_model_output", RetrySafe: readOnly,
			Summary: "The model sent back an empty answer.",
			Repair:  "Try again, or choose another model in Models."}
	}
	if diagnostic != nil && diagnostic.Transport == "cli" {
		return &worksession.RequestRecovery{Kind: "worker_unavailable", RetrySafe: readOnly, Summary: "The coding tool it was using stopped working. What it finished is kept.", Repair: "Check that tool in Models, then try again. Don't repeat anything that may already have been sent or changed."}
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
		result.Summary = "The model service didn't accept your key or sign-in."
		result.Repair = "Fix it in Models, then try again."
	case 403, 404:
		result.Kind = "model_access"
		result.Summary = "Your account can't use this model."
		result.Repair = "Choose another model in Models, then try again."
	case 402:
		result.Kind = "provider_budget"
		result.Summary = "Your account with the model service is out of credit or needs attention."
		result.Repair = "Check that account, then try again."
	case 429:
		result.Kind = "rate_limit"
		result.Summary = "The model service is too busy or you've reached its limit."
		result.Repair = "Wait a little, then try again."
	default:
		return nil
	}
	if !readOnly {
		result.Repair = "See what it already did before trying again. Something may have been sent or changed."
	}
	return result
}
