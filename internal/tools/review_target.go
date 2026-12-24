package tools

import "context"

// ReviewTarget says what a browser step acts on, in the page's own words, so a
// review can name the button instead of an opaque reference. It is untrusted
// page content.
type ReviewTarget struct {
	URL, Title, Role, Name string
	Sensitive              bool
	Text                   string // the start of the page, for the second check only
}

// Label is the short form shown on the review card.
func (t ReviewTarget) Label() string {
	place := t.URL
	if t.Title != "" {
		place = t.Title + " (" + t.URL + ")"
	}
	if t.Name == "" && t.Role == "" {
		return place
	}
	element := t.Role
	if t.Name != "" {
		element += " “" + t.Name + "”"
	}
	return element + " on " + place
}

type reviewTargetKey struct{}

func withReviewTarget(ctx context.Context, target ReviewTarget) context.Context {
	return context.WithValue(ctx, reviewTargetKey{}, target)
}

// ReviewTargetFrom is empty for anything that is not a browser step.
func ReviewTargetFrom(ctx context.Context) ReviewTarget {
	target, _ := ctx.Value(reviewTargetKey{}).(ReviewTarget)
	return target
}
