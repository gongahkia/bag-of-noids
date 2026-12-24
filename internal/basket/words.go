package basket

import "time"

// Review is what the person sees before something leaves for a friend: the
// exact words that will be sent.
type Review struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	Asked string `json:"asked,omitempty"`
}

func span(start, end time.Time) string {
	start, end = start.Local(), end.Local()
	if start.Format(time.DateOnly) == end.Format(time.DateOnly) {
		return start.Format("Mon 2 Jan 15:04") + "–" + end.Format("15:04")
	}
	return start.Format("Mon 2 Jan 15:04") + " to " + end.Format("Mon 2 Jan 15:04")
}

// Words says a request as a person would ask it.
func (r Request) Words() string {
	switch r.Kind {
	case FreeBusy:
		return "When are you free, " + span(r.Start, r.End) + "?"
	case Plans:
		return "What are your plans, " + span(r.Start, r.End) + "?"
	case Setup:
		return "How is your Bag of Noids set up?"
	case Gift:
		return "Would you like my plugin “" + r.Text + "”?"
	}
	return r.Text
}

// Answer says what came back, one thing a line.
func (o Outgoing) Answer() []string {
	r := o.Reply
	switch {
	case r == nil:
		return []string{"No answer yet."}
	case r.Declined:
		return []string{"They chose not to answer."}
	case r.Text != "":
		return []string{r.Text}
	}
	lines := []string{}
	for _, fact := range r.Setup {
		lines = append(lines, fact.Name+": "+fact.Value)
	}
	for _, event := range r.Events {
		lines = append(lines, span(event.Start, event.End)+" · "+event.Title)
	}
	for _, busy := range r.Busy {
		lines = append(lines, "Busy "+span(busy.Start, busy.End))
	}
	if len(lines) > 0 {
		return lines
	}
	if o.Request.Kind == Plans {
		return []string{"Nothing planned then."}
	}
	return []string{"Free the whole time."}
}
